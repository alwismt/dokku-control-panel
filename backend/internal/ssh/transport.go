package ssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

func dialSSH(ctx context.Context, target Target) (*ssh.Client, error) {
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

func (m *SSHManager) Run(parent context.Context, id string, target Target, command string, timeout time.Duration, maxBuffer int) ExecResult {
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
func (m *SSHManager) Stream(id string, target Target, command string, timeout time.Duration, h StreamHandlers, continuous bool) StreamHandle {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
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
		err = session.Run(command)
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

func intPtr(n int) *int { return &n }

type closeHandle func()

func (h closeHandle) Close() { h() }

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
