package executor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

func dialSSH(ctx context.Context, target SSHTarget) (*ssh.Client, error) {
	var auths []ssh.AuthMethod
	if target.PrivateKey != "" {
		signer, err := ssh.ParsePrivateKey([]byte(target.PrivateKey))
		if err != nil {
			return nil, fmt.Errorf("SSH private key could not be parsed")
		}
		auths = append(auths, ssh.PublicKeys(signer))
	} else if target.Password != "" {
		auths = append(auths, ssh.Password(target.Password))
	}
	if len(auths) == 0 {
		return nil, fmt.Errorf("SSH target has no credentials")
	}
	cfg := &ssh.ClientConfig{User: target.Username, Auth: auths, HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	address := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(dialCtx, func() { conn.Close() })
	c, chans, reqs, err := ssh.NewClientConn(conn, address, cfg)
	stop()
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := dialCtx.Err(); err != nil {
		c.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func remoteBinary(target SSHTarget, binary Binary) string {
	switch binary {
	case BinaryDocker:
		return "/usr/bin/docker"
	case BinarySS:
		return "/usr/bin/ss"
	default:
		return target.DokkuBin
	}
}

func RunSSH(target SSHTarget, spec RunSpec) ExecResult {
	return RunSSHContext(context.Background(), target, spec)
}
func RunSSHContext(ctx context.Context, target SSHTarget, spec RunSpec) ExecResult {
	return RunSSHCommand(ctx, target, BuildRemoteCommand(remoteBinary(target, spec.Binary), spec.Argv), spec.Timeout, spec.MaxBuffer)
}

// RunSSHCommand transports an internal fixed probe or a command built by BuildOperation.
// Callers must never pass arbitrary request-provided shell commands.
func RunSSHCommand(parent context.Context, target SSHTarget, command string, timeout time.Duration, maxBuffer int) ExecResult {
	manager := NewSSHManager()
	defer manager.Close()
	return manager.run(parent, "standalone", target, command, timeout, maxBuffer)
}
func (m *SSHManager) run(parent context.Context, id string, target SSHTarget, command string, timeout time.Duration, maxBuffer int) ExecResult {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var out, errb limitBuffer
	out.max, errb.max = maxBuffer, maxBuffer
	var exit *int
	run := func() error {
		session, release, err := m.session(ctx, id, target, false)
		if err != nil {
			return fmt.Errorf("SSH session failed: %w", err)
		}
		defer release()
		session.Stdout, session.Stderr = &out, &errb
		err = session.Run(command)
		if err == nil {
			exit = intPtr(0)
		} else {
			var ee *ssh.ExitError
			if errors.As(err, &ee) {
				exit = intPtr(ee.ExitStatus())
			}
		}
		return err
	}
	err := run()
	if err != nil && exit == nil {
		_, _ = errb.Write([]byte("\nSSH execution failed: " + err.Error()))
	}
	timedOut := ctx.Err() == context.DeadlineExceeded
	truncated := out.truncated || errb.truncated
	return ExecResult{Ok: err == nil && ctx.Err() == nil && !truncated, ExitCode: exit, Stdout: out.String(), Stderr: errb.String(), TimedOut: timedOut, Truncated: truncated, DurationMs: time.Since(started).Milliseconds()}
}

// StreamSSH owns the connection until output has drained and emits exactly one end.
func StreamSSH(target SSHTarget, spec StreamSpec, h StreamHandlers) StreamHandle {
	manager := NewSSHManager()
	return manager.stream("standalone", target, spec, h, false, true)
}
func (m *SSHManager) stream(id string, target SSHTarget, spec StreamSpec, h StreamHandlers, continuous, owned bool) StreamHandle {
	ctx, cancel := context.WithTimeout(context.Background(), spec.Timeout)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		if owned {
			defer m.Close()
		}
		end := StreamEnd{Reason: "error"}
		defer func() {
			if ctx.Err() == context.DeadlineExceeded {
				end = StreamEnd{Reason: "timeout"}
			} else if ctx.Err() != nil {
				end = StreamEnd{Reason: "closed"}
			}
			h.OnEnd(end)
		}()
		session, release, err := m.session(ctx, id, target, continuous)
		if err != nil {
			end.Error = "SSH session failed: " + err.Error()
			return
		}
		defer release()
		// Serialize callbacks so final output is fully persisted before OnEnd.
		var mu sync.Mutex
		session.Stdout = streamWriter{write: func(p []byte) { mu.Lock(); defer mu.Unlock(); h.OnData(StreamChunk{Stream: "stdout", Data: string(p)}) }}
		session.Stderr = streamWriter{write: func(p []byte) { mu.Lock(); defer mu.Unlock(); h.OnData(StreamChunk{Stream: "stderr", Data: string(p)}) }}
		err = session.Run(BuildRemoteCommand(remoteBinary(target, spec.Binary), spec.Argv))
		if err == nil {
			end = StreamEnd{Reason: "exit", ExitCode: intPtr(0)}
			return
		}
		var ee *ssh.ExitError
		if errors.As(err, &ee) {
			end = StreamEnd{Reason: "exit", ExitCode: intPtr(ee.ExitStatus())}
		} else {
			end.Error = "SSH execution failed: " + err.Error()
		}
	}()
	return closeHandle(func() { cancel(); <-done })
}

type streamWriter struct{ write func([]byte) }

func (w streamWriter) Write(p []byte) (int, error) { w.write(p); return len(p), nil }
