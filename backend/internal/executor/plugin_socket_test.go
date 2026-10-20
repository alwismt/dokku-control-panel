package executor

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
)

type pluginCaptureRunner struct {
	unary  chan RunSpec
	stream chan StreamSpec
}

func (r pluginCaptureRunner) RunContext(_ context.Context, spec RunSpec) ExecResult {
	r.unary <- spec
	return ExecResult{Ok: true, ExitCode: intPtr(0)}
}
func (r pluginCaptureRunner) Stream(spec StreamSpec, h StreamHandlers) StreamHandle {
	r.stream <- spec
	h.OnEnd(StreamEnd{Reason: "exit", ExitCode: intPtr(0)})
	return closeHandle(func() {})
}

func TestPrivilegedExecutorReconstructsPluginSetupPrivileges(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tls-exec-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "e.sock")
	runner := pluginCaptureRunner{unary: make(chan RunSpec, 1), stream: make(chan StreamSpec, 1)}
	s, err := startSocketServer(SocketConfig{SocketPath: path, DokkuBin: "/usr/bin/dokku", SocketMode: 0600, SocketGID: -1}, runner, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(config.Config{ExecutorSocket: path})
	defer e.Close()
	end := make(chan StreamEnd, 1)
	h, err := e.OpenStream("plugin.install", map[string]any{"plugin": "letsencrypt"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }}, RequestMeta{ServerID: "local"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	select {
	case spec := <-runner.stream:
		if !spec.Privileged || len(spec.Argv) != 4 || spec.Argv[1] != letsencryptRepo {
			t.Fatal(spec)
		}
	case <-time.After(time.Second):
		t.Fatal("socket install did not dispatch")
	}
	select {
	case e := <-end:
		if e.Reason != "exit" {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("socket stream did not end")
	}
	result, err := e.Execute(context.Background(), "letsencrypt.renewal.add", nil, RequestMeta{ServerID: "local"})
	if err != nil || !result.Ok {
		t.Fatal(result, err)
	}
	if spec := <-runner.unary; !spec.Privileged || spec.Argv[0] != "letsencrypt:cron-job" {
		t.Fatal(spec)
	}
}
