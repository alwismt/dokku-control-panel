package executor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
)

type Executor struct {
	Config        config.Config
	ResolveTarget func(context.Context, string) (SSHTarget, error)
	fixtures      *FixtureExecutor
	runner        *Runner
	SSH           *sshtransport.SSHManager
}

func New(cfg config.Config) *Executor {
	maxSessions := cfg.SSHMaxSessions
	if maxSessions == 0 {
		maxSessions = 10
	}
	e := &Executor{Config: cfg, runner: NewRunner(cfg.DokkuBin), SSH: sshtransport.NewSSHManager(maxSessions)}
	if cfg.UseFixtures && os.Getenv("NODE_ENV") != "production" {
		e.fixtures = NewFixtureExecutor()
	}
	return e
}

func (e *Executor) SSHSessionStats(serverID string) sshtransport.SessionStats {
	return e.SSH.SessionStats(serverID)
}
func (e *Executor) Execute(ctx context.Context, op string, args map[string]any, meta RequestMeta) (ExecResult, error) {
	built, err := BuildOperation(op, args)
	if err != nil {
		return ExecResult{}, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	if built.Spec.Mode != ModeUnary {
		return ExecResult{}, fmt.Errorf("%s is a streaming operation", op)
	}
	if e.Mode(meta.ServerID) == "ssh" {
		target, err := e.Target(ctx, meta.ServerID)
		if err != nil {
			return ExecResult{}, err
		}
		result, err := e.SSH.RunPrepared(ctx, meta.ServerID, transportTarget(target), func(mode sshtransport.CommandMode) (string, error) {
			return remoteOperationCommand(target, mode, built)
		}, built.Spec.Timeout, built.Spec.MaxBuffer)
		return ExecResult(result), err
	}
	if e.fixtures != nil {
		return e.fixtures.Run(op, built.Args), nil
	}
	if e.Config.ExecutorSocket != "" {
		return e.socketCall(ctx, op, built.Args, built.Spec.Timeout, built.Spec.MaxBuffer, meta)
	}
	return e.runner.RunContext(ctx, RunSpec{Privileged: built.Spec.Privileged, Argv: built.Argv, Timeout: built.Spec.Timeout, MaxBuffer: built.Spec.MaxBuffer, Binary: built.Binary}), nil
}
func (e *Executor) OpenStream(op string, args map[string]any, h StreamHandlers, meta RequestMeta) (StreamHandle, error) {
	built, err := BuildOperation(op, args)
	if err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	if built.Spec.Mode != ModeStream {
		return nil, fmt.Errorf("%s is not a streaming operation", op)
	}
	if e.Mode(meta.ServerID) == "ssh" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		target, err := e.Target(ctx, meta.ServerID)
		if err != nil {
			return nil, err
		}
		mode, err := e.SSH.CommandMode(ctx, meta.ServerID, transportTarget(target))
		if err != nil {
			return nil, err
		}
		if _, err := remoteOperationCommand(target, mode, built); err != nil {
			return nil, err
		}
		return e.SSH.StreamPrepared(meta.ServerID, transportTarget(target), func(mode sshtransport.CommandMode) (string, error) {
			return remoteOperationCommand(target, mode, built)
		}, built.Spec.Timeout, transportHandlers(h), !built.Spec.Mutating), nil
	}
	if e.fixtures != nil {
		return e.fixtures.Stream(op, built.Args, h), nil
	}
	if e.Config.ExecutorSocket != "" {
		return e.socketStream(op, built.Args, built.Spec.Timeout, h, meta), nil
	}
	return e.runner.Stream(StreamSpec{Privileged: built.Spec.Privileged, Argv: built.Argv, Timeout: built.Spec.Timeout, Binary: built.Binary}, h), nil
}
func (e *Executor) socketCall(ctx context.Context, op string, args map[string]any, timeout time.Duration, max int, meta RequestMeta) (ExecResult, error) {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "unix", e.Config.ExecutorSocket)
	if err != nil {
		return ExecResult{}, e.socketConnectError(err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(timeout + 5*time.Second))
	req := map[string]any{"requestId": meta.RequestID, "op": op, "args": args, "actor": meta.Actor}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return ExecResult{}, err
	}
	scanner := bufio.NewScanner(conn)
	// Each output stream can contain max bytes; JSON can escape one byte to six.
	scanner.Buffer(make([]byte, 0, 64*1024), max*12+64*1024)
	for scanner.Scan() {
		var frame struct {
			Type    string     `json:"type"`
			Result  ExecResult `json:"result"`
			Code    string     `json:"code"`
			Message string     `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &frame); err != nil {
			return ExecResult{}, err
		}
		if frame.Type == "result" {
			return frame.Result, nil
		}
		if frame.Type == "error" {
			return ExecResult{}, fmt.Errorf("%s", frame.Message)
		}
	}
	if err := scanner.Err(); err != nil {
		return ExecResult{}, err
	}
	return ExecResult{}, fmt.Errorf("executor disconnected before returning a result")
}

func (e *Executor) socketConnectError(err error) error {
	return fmt.Errorf("Cannot connect to the configured panel executor at %q; check that the panel executor service is running and its Unix socket is accessible: %w", e.Config.ExecutorSocket, err)
}

// Mode is the single source of truth for execution and displayed transport.
func (e *Executor) Mode(serverID string) string {
	if serverID != "" && serverID != serverctx.LocalServerID {
		return "ssh"
	}
	if e.fixtures != nil {
		return "fixtures"
	}
	if e.Config.ExecutorSocket != "" {
		return "socket"
	}
	return "local"
}

func (e *Executor) Target(ctx context.Context, serverID string) (SSHTarget, error) {
	if e.ResolveTarget == nil {
		return SSHTarget{}, fmt.Errorf("SSH target resolver is unavailable")
	}
	return e.ResolveTarget(ctx, serverID)
}

func (e *Executor) socketStream(op string, args map[string]any, timeout time.Duration, h StreamHandlers, meta RequestMeta) StreamHandle {
	ctx, cancel := context.WithTimeout(context.Background(), timeout+5*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		end := StreamEnd{Reason: "error", Error: "Executor disconnected before stream completion"}
		defer func() {
			if ctx.Err() == context.DeadlineExceeded {
				end = StreamEnd{Reason: "timeout"}
			} else if ctx.Err() != nil {
				end = StreamEnd{Reason: "closed"}
			}
			h.OnEnd(end)
		}()
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", e.Config.ExecutorSocket)
		if err != nil {
			end.Error = e.socketConnectError(err).Error()
			return
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		defer stop()
		if err := json.NewEncoder(conn).Encode(map[string]any{"requestId": meta.RequestID, "op": op, "args": args, "actor": meta.Actor}); err != nil {
			end.Error = err.Error()
			return
		}
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 4096), 1024*1024)
		for scanner.Scan() {
			var f struct {
				Type, Stream, Data, Reason, Error, Message string
				ExitCode                                   *int
			}
			if err := json.Unmarshal(scanner.Bytes(), &f); err != nil {
				end.Error = "Invalid executor stream frame"
				return
			}
			switch f.Type {
			case "data":
				h.OnData(StreamChunk{Stream: f.Stream, Data: f.Data})
			case "end":
				end = StreamEnd{ExitCode: f.ExitCode, Reason: f.Reason, Error: f.Error}
				return
			case "error":
				end.Error = f.Message
				if end.Error == "" {
					end.Error = f.Error
				}
				return
			}
		}
		if err := scanner.Err(); err != nil {
			end.Error = err.Error()
		}
	}()
	return closeHandle(func() { cancel(); <-done })
}

type SSHTarget struct {
	Host       string
	Port       int
	Username   string
	Password   string `json:"-"`
	PrivateKey string `json:"-"`
	Passphrase string `json:"-"`
	DokkuBin   string
}

func (e *Executor) Close() { e.SSH.Close() }

// RunProbe accepts internal constant probes only, never request-provided shell text.
func (e *Executor) RunProbe(ctx context.Context, serverID string, command string, timeout time.Duration, maxBuffer int) (ExecResult, error) {
	target, err := e.Target(ctx, serverID)
	if err != nil {
		return ExecResult{}, err
	}
	result, err := e.SSH.RunPrepared(ctx, serverID, transportTarget(target), func(mode sshtransport.CommandMode) (string, error) {
		if mode != sshtransport.ShellMode {
			return "", shellRequired()
		}
		return command, nil
	}, timeout, maxBuffer)
	return ExecResult(result), err
}
