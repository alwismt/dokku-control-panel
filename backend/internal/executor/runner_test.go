package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func scriptRunner(t *testing.T, script string) *Runner {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dokku")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return NewRunner(path)
}
func TestRunnerBoundsTimeoutEnvironmentAndArgv(t *testing.T) {
	t.Setenv("BETTER_AUTH_SECRET", "do-not-inherit")
	r := scriptRunner(t, `printf '%s\n' "$1" "${BETTER_AUTH_SECRET:-clean}"`)
	result := r.Run(RunSpec{Argv: []string{"$(id); literal"}, Timeout: 5 * time.Second, MaxBuffer: 1000})
	if !result.Ok || result.Stdout != "$(id); literal\nclean\n" {
		t.Fatal(result)
	}
	r = scriptRunner(t, "printf 1234567890")
	result = r.Run(RunSpec{Timeout: 5 * time.Second, MaxBuffer: 5})
	if result.Ok || !result.Truncated || result.Stdout != "12345" {
		t.Fatal(result)
	}
	r = scriptRunner(t, "sleep 30 &\nwait\n")
	started := time.Now()
	result = r.Run(RunSpec{Timeout: 50 * time.Millisecond, MaxBuffer: 100})
	if !result.TimedOut || time.Since(started) > 2*time.Second {
		t.Fatal(result)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started = time.Now()
	result = r.RunContext(ctx, RunSpec{Timeout: time.Minute, MaxBuffer: 100})
	if result.Ok || time.Since(started) > time.Second {
		t.Fatal(result)
	}
}
func TestRunnerStreamTimeoutAndOutput(t *testing.T) {
	r := scriptRunner(t, "echo ready\nsleep 30 &\nwait\n")
	done := make(chan StreamEnd, 1)
	var output strings.Builder
	h := r.Stream(StreamSpec{Timeout: 100 * time.Millisecond}, StreamHandlers{OnData: func(c StreamChunk) { output.WriteString(c.Data) }, OnEnd: func(end StreamEnd) { done <- end }})
	defer h.Close()
	select {
	case end := <-done:
		if end.Reason != "timeout" {
			t.Fatalf("%#v %s", end, output.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stream timeout failed")
	}
	r = scriptRunner(t, "echo ready\n")
	done = make(chan StreamEnd, 1)
	h = r.Stream(StreamSpec{Timeout: 5 * time.Second}, StreamHandlers{OnData: func(c StreamChunk) { output.WriteString(c.Data) }, OnEnd: func(end StreamEnd) { done <- end }})
	defer h.Close()
	select {
	case end := <-done:
		if end.Reason != "exit" || !strings.Contains(output.String(), "ready") {
			t.Fatal(end, output.String())
		}
	case <-time.After(6 * time.Second):
		t.Fatal("stream did not exit")
	}
}
