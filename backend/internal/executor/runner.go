package executor

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type Runner struct {
	DokkuBin string
	Env      []string
}
type RunSpec struct {
	Argv      []string
	Timeout   time.Duration
	MaxBuffer int
	Binary    Binary
}
type StreamSpec struct {
	Argv    []string
	Timeout time.Duration
	Binary  Binary
}

func NewRunner(dokkuBin string) *Runner { return &Runner{DokkuBin: dokkuBin, Env: minimalEnv()} }
func minimalEnv() []string {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	home := os.Getenv("HOME")
	if home == "" {
		home = "/"
	}
	return []string{"PATH=" + path, "HOME=" + home, "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "TERM=dumb", "NO_COLOR=1"}
}
func (r *Runner) binPath(b Binary) string {
	switch b {
	case BinaryDocker:
		return "/usr/bin/docker"
	case BinarySS:
		return "/usr/bin/ss"
	default:
		return r.DokkuBin
	}
}
func (r *Runner) Run(spec RunSpec) ExecResult {
	return r.RunContext(context.Background(), spec)
}
func (r *Runner) RunContext(parent context.Context, spec RunSpec) ExecResult {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, spec.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.binPath(spec.Binary), spec.Argv...)
	cmd.Env = r.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var out, errb limitBuffer
	out.max = spec.MaxBuffer
	errb.max = spec.MaxBuffer
	out.onLimit = cancel
	errb.onLimit = cancel
	cmd.Stdout = &out
	cmd.Stderr = &errb
	e := cmd.Run()
	// Descendants must not survive their allowlisted parent, even after a normal exit.
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	dur := time.Since(started).Milliseconds()
	timed := ctx.Err() == context.DeadlineExceeded
	trunc := out.truncated || errb.truncated
	code := 0
	ok := e == nil && !timed && !trunc
	var exit *int
	if e != nil {
		var ee *exec.ExitError
		if errors.As(e, &ee) {
			code = ee.ExitCode()
			exit = &code
		}
	} else {
		exit = &code
	}
	stderr := errb.String()
	if e != nil && exit == nil && stderr == "" {
		stderr = "Failed to run " + string(spec.Binary) + " (" + e.Error() + ")"
	}
	return ExecResult{Ok: ok, ExitCode: exit, Stdout: out.String(), Stderr: stderr, TimedOut: timed, Truncated: trunc, DurationMs: dur}
}

type limitBuffer struct {
	buffer    bytes.Buffer
	max       int
	truncated bool
	onLimit   func()
}

func (b *limitBuffer) String() string { return b.buffer.String() }

func (b *limitBuffer) Write(p []byte) (int, error) {
	if b.max <= 0 {
		return len(p), nil
	}
	remain := b.max - b.buffer.Len()
	if remain <= 0 {
		b.truncated = true
		if b.onLimit != nil {
			b.onLimit()
		}
		return len(p), nil
	}
	if len(p) > remain {
		b.truncated = true
		b.buffer.Write(p[:remain])
		if b.onLimit != nil {
			b.onLimit()
		}
		return len(p), nil
	}
	return b.buffer.Write(p)
}

type processHandle struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	done   chan struct{}
}

func (h *processHandle) Close() {
	select {
	case <-h.done:
		return
	default:
	}
	h.cancel()
	if h.cmd != nil && h.cmd.Process != nil {
		_ = syscall.Kill(-h.cmd.Process.Pid, syscall.SIGTERM)
	}
	select {
	case <-h.done:
	case <-time.After(2 * time.Second):
		if h.cmd != nil && h.cmd.Process != nil {
			_ = syscall.Kill(-h.cmd.Process.Pid, syscall.SIGKILL)
		}
		<-h.done
	}
}
func (r *Runner) Stream(spec StreamSpec, handlers StreamHandlers) StreamHandle {
	ctx, cancel := context.WithTimeout(context.Background(), spec.Timeout)
	cmd := exec.CommandContext(ctx, r.binPath(spec.Binary), spec.Argv...)
	cmd.Env = r.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	done := make(chan struct{})
	h := &processHandle{cancel: cancel, cmd: cmd, done: done}
	if err := cmd.Start(); err != nil {
		go func() {
			defer close(done)
			defer cancel()
			handlers.OnEnd(StreamEnd{Reason: "error", Error: err.Error()})
		}()
		return h
	}
	var readers sync.WaitGroup
	readers.Add(2)
	go func() { defer readers.Done(); scanPipe(stdout, "stdout", handlers) }()
	go func() { defer readers.Done(); scanPipe(stderr, "stderr", handlers) }()
	stop := context.AfterFunc(ctx, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	go func() {
		defer close(done)
		defer cancel()
		defer stop()
		readers.Wait()
		err := cmd.Wait()
		if ctx.Err() == context.DeadlineExceeded {
			handlers.OnEnd(StreamEnd{Reason: "timeout"})
			return
		}
		if ctx.Err() != nil {
			handlers.OnEnd(StreamEnd{Reason: "closed"})
			return
		}
		code := 0
		var exit *int
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
				exit = &code
			} else {
				handlers.OnEnd(StreamEnd{Reason: "error", Error: err.Error()})
				return
			}
		} else {
			exit = &code
		}
		handlers.OnEnd(StreamEnd{ExitCode: exit, Reason: "exit"})
	}()
	return h
}
func scanPipe(rdr interface{ Read([]byte) (int, error) }, stream string, h StreamHandlers) {
	buf := make([]byte, 4096)
	for {
		n, err := rdr.Read(buf)
		if n > 0 {
			h.OnData(StreamChunk{Stream: stream, Data: string(buf[:n])})
		}
		if err != nil {
			return
		}
	}
}
func intPtr(n int) *int     { return &n }
func atoiPtr(s string) *int { n, _ := strconv.Atoi(s); return &n }
