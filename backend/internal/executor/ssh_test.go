package executor

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func sshTestTarget(t *testing.T, run func(string, ssh.Channel), connected ...func()) SSHTarget {
	return SSHTarget{Host: "127.0.0.1", Port: testkit.SSHServer(t, run, connected...), Username: "test", Password: "test", DokkuBin: "/custom/dokku"}
}
func TestRemoteSelectionBypassesFixturesAndMissingLocalSocket(t *testing.T) {
	commands := make(chan string, 4)
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		commands <- command
		io.WriteString(ch, "remote output\n")
		io.WriteString(ch.Stderr(), "remote diagnostic\n")
		testkit.SSHExit(ch, 0)
	})
	e := New(config.Config{UseFixtures: true, ExecutorSocket: filepath.Join(t.TempDir(), "missing.sock")})
	e.ResolveTarget = func(ctx context.Context, id string) (SSHTarget, error) {
		if id != "remote" {
			t.Errorf("wrong server %s", id)
		}
		return target, nil
	}
	if e.Mode("remote") != "ssh" || e.Mode("local") != "fixtures" {
		t.Fatal("wrong transport precedence")
	}
	res, err := e.Execute(context.Background(), "version", map[string]any{}, RequestMeta{ServerID: "remote"})
	if err != nil || !res.Ok || res.Stdout != "remote output\n" || res.Stderr != "remote diagnostic\n" {
		t.Fatalf("result %#v, %v", res, err)
	}
	if got := <-commands; got != "/custom/dokku version" {
		t.Fatal(got)
	}
	end := make(chan StreamEnd, 1)
	h, err := e.OpenStream("apps.create", map[string]any{"app": "demo"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }}, RequestMeta{ServerID: "remote"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	select {
	case result := <-end:
		if result.Reason != "exit" || result.ExitCode == nil || *result.ExitCode != 0 {
			t.Fatal(result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream stuck")
	}
	if got := <-commands; got != "/custom/dokku apps:create demo" {
		t.Fatal(got)
	}
}
func TestSocketDisconnectAlwaysEndsStream(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dokku-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "executor.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			buf := make([]byte, 1024)
			conn.Read(buf)
			io.WriteString(conn, "{\"type\":\"data\",\"stream\":\"stderr\",\"data\":\"failure\"}\n")
		}
	}()
	e := New(config.Config{ExecutorSocket: path})
	end := make(chan StreamEnd, 2)
	h, err := e.OpenStream("apps.create", map[string]any{"app": "demo"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }}, RequestMeta{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-end:
		if result.Reason != "error" || !strings.Contains(result.Error, "disconnected") {
			t.Fatal(result)
		}
	case <-time.After(time.Second):
		t.Fatal("missing end")
	}
	h.Close()
	h.Close()
}
