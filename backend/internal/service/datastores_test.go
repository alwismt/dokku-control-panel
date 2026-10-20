package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestDatastoreLogContainer(t *testing.T) {
	meta := dokku.RequestMeta{ServerID: "remote", Actor: "admin@example.test", RequestID: "request"}
	for _, plugin := range servicePlugins {
		t.Run(plugin, func(t *testing.T) {
			run := func(ctx context.Context, op string, args map[string]any, got dokku.RequestMeta) (dokku.ExecResult, error) {
				if op != "service.info" || !reflect.DeepEqual(args, map[string]any{"plugin": plugin, "name": "main"}) || got != meta {
					t.Fatalf("wrong request: %s %#v %#v", op, args, got)
				}
				return dokku.ExecResult{Ok: true, Stdout: "=====> information\n       Id: abc123def456\n       Dsn: redis://u:secret@localhost\n"}, nil
			}
			id, err := datastoreLogContainer(context.Background(), run, plugin, "main", meta)
			if err != nil || id != "abc123def456" {
				t.Fatalf("%s %v", id, err)
			}
		})
	}
	for _, tc := range []struct {
		out  string
		code string
	}{
		{"Status: stopped\n", "NOT_FOUND"}, {"Id: -\n", "NOT_FOUND"}, {"Id: --bad\n", "FAILED"}, {"Id: $(id)\n", "FAILED"},
	} {
		_, err := datastoreLogContainer(context.Background(), func(context.Context, string, map[string]any, dokku.RequestMeta) (dokku.ExecResult, error) {
			return dokku.ExecResult{Ok: true, Stdout: tc.out}, nil
		}, "redis", "cache", meta)
		var de *dokku.Error
		if !errors.As(err, &de) || de.Code != tc.code {
			t.Fatalf("%q: %v", tc.out, err)
		}
	}
	_, err := datastoreLogContainer(context.Background(), func(context.Context, string, map[string]any, dokku.RequestMeta) (dokku.ExecResult, error) {
		return dokku.ExecResult{Stderr: "service does not exist"}, nil
	}, "redis", "cache", meta)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatal(err)
	}
}

func TestDatastoreSnapshotUsesResolvedDockerContainer(t *testing.T) {
	dir := t.TempDir()
	dokkuBin := filepath.Join(dir, "dokku")
	if err := os.WriteFile(dokkuBin, []byte("#!/bin/sh\n[ \"$1 $2\" = 'redis:info cache' ] || exit 2\nprintf 'Id: abc123def456\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	dockerBin := filepath.Join(dir, "docker")
	if err := os.WriteFile(dockerBin, []byte("#!/bin/sh\n[ \"$*\" = 'logs --tail 200 abc123def456' ] || exit 3\necho stdout-log\necho stderr-log >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	exec := executor.New(config.Config{DokkuBin: dokkuBin})
	defer exec.Close()
	stores := NewDatastores(exec)
	out, err := stores.Logs(context.Background(), "redis", "cache", 200, nil)
	if err != nil || !strings.Contains(out, "stdout-log") || !strings.Contains(out, "stderr-log") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := stores.Logs(context.Background(), "redis", "cache", 1001, nil); err == nil {
		t.Fatal("accepted excessive lines")
	}
}

func TestDatastoreLogStreamUsesSelectedSSHServer(t *testing.T) {
	commands := make(chan string, 4)
	port := testkit.SSHServer(t, func(command string, ch ssh.Channel) {
		commands <- command
		if strings.Contains(command, "redis:info") {
			io.WriteString(ch, "Id: abc123def456\n")
		} else {
			io.WriteString(ch, "backlog\n")
			io.WriteString(ch.Stderr(), "later diagnostic\n")
		}
		testkit.SSHExit(ch, 0)
	})
	exec := executor.New(config.Config{UseFixtures: true, ExecutorSocket: "/missing/executor.sock"})
	defer exec.Close()
	exec.ResolveTarget = func(_ context.Context, id string) (executor.SSHTarget, error) {
		if id != "selected" {
			t.Errorf("wrong server: %s", id)
		}
		return executor.SSHTarget{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DokkuBin: "/custom/dokku"}, nil
	}
	ctx := serverctx.WithServerID(context.Background(), "selected")
	chunks := make(chan executor.StreamChunk, 32)
	done := make(chan executor.StreamEnd, 1)
	handle, err := NewDatastores(exec).OpenLogs(ctx, "redis", "cache", 500, &model.Actor{Email: "admin@example.test"}, executor.StreamHandlers{OnData: func(c executor.StreamChunk) { chunks <- c }, OnEnd: func(e executor.StreamEnd) { done <- e }})
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	select {
	case end := <-done:
		if end.Reason != "exit" {
			t.Fatal(end)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stream stuck")
	}
	for _, want := range []string{"/custom/dokku redis:info cache", "/usr/bin/docker logs -f --tail 500 abc123def456"} {
		if got := <-commands; got != want {
			t.Fatalf("%q want %q", got, want)
		}
	}
	output := map[string]string{}
	for len(chunks) > 0 {
		chunk := <-chunks
		output[chunk.Stream] += chunk.Data
	}
	if output["stdout"] != "backlog\n" || output["stderr"] != "later diagnostic\n" {
		t.Fatalf("missing output: %#v", output)
	}
}

func TestDatastoreLogFixtures(t *testing.T) {
	exec := executor.New(config.Config{UseFixtures: true})
	defer exec.Close()
	stores := NewDatastores(exec)
	out, err := stores.Logs(context.Background(), "redis", "cache", 200, nil)
	if err != nil || !strings.Contains(out, "redis cache ready") {
		t.Fatalf("%q %v", out, err)
	}
	chunks := make(chan executor.StreamChunk, 4)
	done := make(chan executor.StreamEnd, 1)
	handle, err := stores.OpenLogs(context.Background(), "redis", "cache", 200, nil, executor.StreamHandlers{OnData: func(c executor.StreamChunk) { chunks <- c }, OnEnd: func(e executor.StreamEnd) { done <- e }})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-chunks:
		if !strings.Contains(c.Data, "cache ready") {
			t.Fatal(c)
		}
	case <-time.After(time.Second):
		t.Fatal("missing backlog")
	}
	handle.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("fixture did not close")
	}
	for _, n := range []int{0, -1, 1001} {
		if err := ValidateServiceLogs("redis", "cache", n); err == nil {
			t.Fatal(fmt.Sprint("accepted ", n))
		}
	}
}

func TestDatastoreStreamPreservesSocketMetadata(t *testing.T) {
	// Keep the path short enough for macOS Unix sockets.
	dir, err := os.MkdirTemp("/tmp", "ds-log-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "e.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	requests := make(chan struct {
		Op, Actor, RequestID string
		Args                 map[string]any
	}, 2)
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			var request struct {
				Op, Actor, RequestID string
				Args                 map[string]any
			}
			if json.NewDecoder(conn).Decode(&request) != nil {
				conn.Close()
				return
			}
			requests <- request
			enc := json.NewEncoder(conn)
			if i == 0 {
				enc.Encode(map[string]any{"type": "result", "result": map[string]any{"ok": true, "stdout": "Id: abc123def456\n"}})
			} else {
				enc.Encode(map[string]any{"type": "data", "stream": "stdout", "data": "initial\n"})
				enc.Encode(map[string]any{"type": "end", "reason": "exit", "exitCode": 0})
			}
			conn.Close()
		}
	}()
	exec := executor.New(config.Config{ExecutorSocket: path})
	defer exec.Close()
	done := make(chan executor.StreamEnd, 1)
	handle, err := NewDatastores(exec).OpenLogs(context.Background(), "redis", "cache", 200, &model.Actor{Email: "actor@example.test"}, executor.StreamHandlers{OnData: func(executor.StreamChunk) {}, OnEnd: func(e executor.StreamEnd) { done <- e }})
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("socket stream stuck")
	}
	info, follow := <-requests, <-requests
	if info.Op != "service.info" || follow.Op != "docker.logs.follow" || info.Actor != "actor@example.test" || follow.Actor != info.Actor || info.RequestID == "" || info.RequestID != follow.RequestID {
		t.Fatalf("metadata lost: %#v %#v", info, follow)
	}
	if follow.Args["container"] != "abc123def456" || follow.Args["lines"] != float64(200) {
		t.Fatalf("wrong follow args: %#v", follow.Args)
	}
}
