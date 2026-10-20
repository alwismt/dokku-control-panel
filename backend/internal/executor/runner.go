package executor

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Runner struct {
	DokkuBin    string
	DockerBin   string
	Env         []string
	dockerPaths []string
}
type RunSpec struct {
	Privileged bool
	Argv       []string
	Timeout    time.Duration
	MaxBuffer  int
	Binary     Binary
}
type StreamSpec struct {
	Privileged bool
	Argv       []string
	Timeout    time.Duration
	Binary     Binary
}

func NewRunner(dokkuBin string) *Runner {
	env := minimalEnv()
	value := func(key string) string {
		for _, entry := range env {
			if v, ok := strings.CutPrefix(entry, key+"="); ok {
				return v
			}
		}
		return ""
	}
	paths := dockerBinaryPaths(runtime.GOOS, value("HOME"), value("PATH"))
	binary, _ := findDockerBinary(paths)
	return &Runner{DokkuBin: dokkuBin, DockerBin: binary, Env: env, dockerPaths: paths}
}
func minimalEnv() []string {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	home := os.Getenv("HOME")
	if home == "" {
		if current, err := user.Current(); err == nil {
			home = current.HomeDir
		}
		if home == "" {
			home = "/"
		}
	}
	env := []string{"PATH=" + path, "HOME=" + home, "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "TERM=dumb", "NO_COLOR=1"}
	// Keep Docker's endpoint/context configuration without inheriting web app
	// secrets or arbitrary process settings. HOME also preserves the saved context.
	for _, key := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH", "DOCKER_API_VERSION"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}
func (r *Runner) binPath(b Binary) (string, error) {
	switch b {
	case BinaryDocker:
		if executableFile(r.DockerBin) {
			return r.DockerBin, nil
		}
		// Do not cache a miss: Docker may be installed or restored after startup.
		// Immutable paths also keep simultaneous discovery and log requests race-free.
		return findDockerBinary(r.dockerPaths)
	case BinarySS:
		return "/usr/bin/ss", nil
	default:
		return r.DokkuBin, nil
	}
}
func (r *Runner) Run(spec RunSpec) ExecResult {
	return r.RunContext(context.Background(), spec)
}
func (r *Runner) RunContext(parent context.Context, spec RunSpec) ExecResult {
	if spec.Privileged && os.Geteuid() != 0 {
		return ExecResult{Stderr: "Plugin setup requires root access. Configure the privileged executor or use a root SSH connection."}
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, spec.Timeout)
	defer cancel()
	binary, err := r.binPath(spec.Binary)
	if err != nil {
		return ExecResult{Stderr: err.Error(), DurationMs: time.Since(started).Milliseconds()}
	}
	cmd := exec.CommandContext(ctx, binary, spec.Argv...)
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
	if spec.Privileged && os.Geteuid() != 0 {
		done := make(chan struct{})
		go func() {
			defer close(done)
			handlers.OnData(StreamChunk{Stream: "stderr", Data: "Plugin setup requires root access. Configure the privileged executor or use a root SSH connection.\n"})
			handlers.OnEnd(StreamEnd{Reason: "error", Error: "Plugin setup requires root access"})
		}()
		return closeHandle(func() { <-done })
	}
	ctx, cancel := context.WithTimeout(context.Background(), spec.Timeout)
	binary, err := r.binPath(spec.Binary)
	if err != nil {
		done := make(chan struct{})
		handle := &processHandle{cancel: cancel, done: done}
		go func() {
			defer close(done)
			defer cancel()
			handlers.OnEnd(StreamEnd{Reason: "error", Error: err.Error()})
		}()
		return handle
	}
	cmd := exec.CommandContext(ctx, binary, spec.Argv...)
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
