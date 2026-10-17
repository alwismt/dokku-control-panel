package executor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"golang.org/x/crypto/ssh"
)

type Executor struct {
	Config   config.Config
	fixtures *FixtureExecutor
	runner   *Runner
}

func New(cfg config.Config) *Executor {
	e := &Executor{Config: cfg, runner: NewRunner(cfg.DokkuBin)}
	if cfg.UseFixtures && os.Getenv("NODE_ENV") != "production" {
		e.fixtures = NewFixtureExecutor()
	}
	return e
}
func (e *Executor) Execute(ctx context.Context, op string, args map[string]any, meta RequestMeta) (ExecResult, error) {
	built, err := BuildOperation(op, args)
	if err != nil {
		return ExecResult{}, err
	}
	if built.Spec.Mode != ModeUnary {
		return ExecResult{}, fmt.Errorf("%s is a streaming operation", op)
	}
	if e.fixtures != nil {
		return e.fixtures.Run(op, built.Args), nil
	}
	if e.Config.ExecutorSocket != "" {
		return e.socketCall(ctx, op, built.Args, built.Spec.Timeout, built.Spec.MaxBuffer, meta)
	}
	return e.runner.Run(RunSpec{Argv: built.Argv, Timeout: built.Spec.Timeout, MaxBuffer: built.Spec.MaxBuffer, Binary: built.Binary}), nil
}
func (e *Executor) OpenStream(op string, args map[string]any, h StreamHandlers, meta RequestMeta) (StreamHandle, error) {
	built, err := BuildOperation(op, args)
	if err != nil {
		return nil, err
	}
	if built.Spec.Mode != ModeStream {
		return nil, fmt.Errorf("%s is not a streaming operation", op)
	}
	if e.fixtures != nil {
		return e.fixtures.Stream(op, built.Args, h), nil
	}
	if e.Config.ExecutorSocket != "" {
		return e.socketStream(op, built.Args, built.Spec.Timeout, h, meta), nil
	}
	return e.runner.Stream(StreamSpec{Argv: built.Argv, Timeout: built.Spec.Timeout, Binary: built.Binary}, h), nil
}
func (e *Executor) socketCall(ctx context.Context, op string, args map[string]any, timeout time.Duration, max int, meta RequestMeta) (ExecResult, error) {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "unix", e.Config.ExecutorSocket)
	if err != nil {
		return ExecResult{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout + 5*time.Second))
	req := map[string]any{"requestId": meta.RequestID, "op": op, "args": args, "actor": meta.Actor}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return ExecResult{}, err
	}
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), max*2+64*1024)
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
	return ExecResult{}, scanner.Err()
}
func (e *Executor) socketStream(op string, args map[string]any, timeout time.Duration, h StreamHandlers, meta RequestMeta) StreamHandle {
	conn, err := net.Dial("unix", e.Config.ExecutorSocket)
	if err != nil {
		go h.OnEnd(StreamEnd{Reason: "error", Error: err.Error()})
		return closeHandle(func() {})
	}
	_ = conn.SetDeadline(time.Now().Add(timeout + 5*time.Second))
	_ = json.NewEncoder(conn).Encode(map[string]any{"requestId": meta.RequestID, "op": op, "args": args, "actor": meta.Actor})
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var f struct {
				Type, Stream, Data, Reason, Error string
				ExitCode                          *int
			}
			if json.Unmarshal(scanner.Bytes(), &f) != nil {
				continue
			}
			if f.Type == "data" {
				h.OnData(StreamChunk{Stream: f.Stream, Data: f.Data})
			}
			if f.Type == "end" {
				h.OnEnd(StreamEnd{ExitCode: f.ExitCode, Reason: f.Reason, Error: f.Error})
				return
			}
			if f.Type == "error" {
				h.OnEnd(StreamEnd{Reason: "error", Error: f.Error})
				return
			}
		}
	}()
	return closeHandle(func() { conn.Close(); <-done })
}

type SSHTarget struct {
	Host                                     string
	Port                                     int
	Username, Password, PrivateKey, DokkuBin string
}

func ShellEscape(arg string) string {
	if arg == "" {
		return "''"
	}
	if regexpSafe(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
}
func regexpSafe(s string) bool {
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("_./:=@%+,-", r)) {
			return false
		}
	}
	return true
}
func BuildRemoteCommand(bin string, argv []string) string {
	parts := append([]string{bin}, argv...)
	for i, p := range parts {
		parts[i] = ShellEscape(p)
	}
	return strings.Join(parts, " ")
}
func RunSSH(target SSHTarget, spec RunSpec) ExecResult {
	auths := []ssh.AuthMethod{}
	if target.PrivateKey != "" {
		if signer, err := ssh.ParsePrivateKey([]byte(target.PrivateKey)); err == nil {
			auths = append(auths, ssh.PublicKeys(signer))
		}
	}
	if target.Password != "" {
		auths = append(auths, ssh.Password(target.Password))
	}
	cfg := &ssh.ClientConfig{User: target.Username, Auth: auths, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 15 * time.Second}
	client, err := ssh.Dial("tcp", fmt.Sprintf("%s:%d", target.Host, target.Port), cfg)
	if err != nil {
		return ExecResult{Ok: false, Stderr: "SSH connection failed: " + err.Error()}
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return ExecResult{Ok: false, Stderr: "SSH session failed: " + err.Error()}
	}
	defer sess.Close()
	bin := target.DokkuBin
	if spec.Binary == BinaryDocker {
		bin = "/usr/bin/docker"
	}
	if spec.Binary == BinarySS {
		bin = "/usr/bin/ss"
	}
	started := time.Now()
	out, err := sess.CombinedOutput(BuildRemoteCommand(bin, spec.Argv))
	code := 0
	exit := &code
	ok := err == nil
	if err != nil {
		if ee, yes := err.(*ssh.ExitError); yes {
			c := ee.ExitStatus()
			exit = &c
		} else {
			exit = nil
		}
	}
	return ExecResult{Ok: ok, ExitCode: exit, Stdout: string(out), DurationMs: time.Since(started).Milliseconds()}
}
