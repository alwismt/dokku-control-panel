package executor

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestRemoteCommandModesAndLiteralArguments(t *testing.T) {
	for _, mode := range []sshtransport.CommandMode{sshtransport.ShellMode, sshtransport.DokkuMode} {
		t.Run(string(mode), func(t *testing.T) {
			argv := []string{"config:set", "example", "VALUE=spaces 'single' \"double\" $HOME $(printf injected); & | < > \\ end", "EMPTY="}
			command, err := remoteCommand(SSHTarget{DokkuBin: "/custom/dokku"}, mode, BinaryDokku, argv)
			if err != nil {
				t.Fatal(err)
			}
			var parser *exec.Cmd
			want := argv
			var got []string
			if mode == sshtransport.DokkuMode {
				// Dokku tokenizes SSH_ORIGINAL_COMMAND with xargs -n 1.
				parser = exec.Command("xargs", "-n", "1")
				parser.Stdin = strings.NewReader(command)
			} else {
				parser = exec.Command("/bin/sh", "-c", "set -- "+command+`; printf '%s\000' "$@"`)
				want = append([]string{"/custom/dokku"}, argv...)
			}
			out, err := parser.Output()
			if err != nil {
				t.Fatal(err)
			}
			if mode == sshtransport.DokkuMode {
				got = strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
			} else {
				got = strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("arguments changed: got %#v want %#v", got, want)
			}
		})
	}
}

func TestRestrictedDokkuExecutionStreamsAndShellGuards(t *testing.T) {
	var mutations, forbidden atomic.Int32
	port := testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
		switch command {
		case sshtransport.ShellProbeCommand:
			testkit.SSHExit(ch, 1)
			return
		case "version":
			io.WriteString(ch, "dokku version 0.38.31\n")
		case "plugin:list":
			io.WriteString(ch, "redis 1.0.0 enabled Redis\n")
		case "apps:list":
			io.WriteString(ch, "example\n")
		case "apps:create example":
			mutations.Add(1)
			io.WriteString(ch.Stderr(), "simulated operation failure\n")
			testkit.SSHExit(ch, 7)
			return
		default:
			forbidden.Add(1)
			io.WriteString(ch.Stderr(), "unexpected raw shell command")
			testkit.SSHExit(ch, 1)
			return
		}
		testkit.SSHExit(ch, 0)
	})
	e := New(config.Config{})
	defer e.Close()
	e.ResolveTarget = func(context.Context, string) (SSHTarget, error) {
		// Restricted keys can belong to any username; detection must use behavior.
		return SSHTarget{Host: "127.0.0.1", Port: port, Username: "root", Password: "test", DokkuBin: "/custom/dokku"}, nil
	}
	ctx := context.Background()
	meta := RequestMeta{ServerID: "remote"}
	for _, op := range []string{"version", "plugin.list", "apps.list"} {
		if result, err := e.Execute(ctx, op, nil, meta); err != nil || !result.Ok {
			t.Fatalf("%s failed: %#v %v", op, result, err)
		}
	}
	ends := make(chan StreamEnd, 1)
	handle, err := e.OpenStream("apps.create", map[string]any{"app": "example"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(end StreamEnd) { ends <- end }}, meta)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	select {
	case end := <-ends:
		if end.ExitCode == nil || *end.ExitCode != 7 || mutations.Load() != 1 {
			t.Fatal("failed mutation was replayed or lost", end)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not finish")
	}
	assertShellRequired := func(err error) {
		t.Helper()
		var de *dokku.Error
		if !errors.As(err, &de) || de.Code != "SSH_SHELL_REQUIRED" || dokku.IsDisconnected(err) || dokku.HTTPStatus(err) != 422 {
			t.Fatalf("incorrect capability error %v", err)
		}
	}
	for _, op := range []string{"docker.ps", "host.ss"} {
		_, err := dokku.RunOp(ctx, Adapt(e), op, nil, dokku.RequestMeta{ServerID: "remote"})
		assertShellRequired(err)
	}
	_, err = e.RunProbe(ctx, "remote", "/bin/sh -c 'host metrics probe'", time.Second, 1024)
	assertShellRequired(err)
	_, err = e.OpenStream("docker.logs.follow", map[string]any{"container": "abc123"}, StreamHandlers{}, meta)
	assertShellRequired(err)
	if forbidden.Load() != 0 {
		t.Fatal("sent host commands to restricted SSH")
	}
}
