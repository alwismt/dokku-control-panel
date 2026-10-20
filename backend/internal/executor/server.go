package executor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

const maxRequestBytes = 2 * MiB
const maxInFlight = 16
const requestIdle = 10 * time.Second

type SocketConfig struct {
	SocketPath, DokkuBin, AuditLogPath string
	SocketMode                         os.FileMode
	SocketGID                          int // -1 keeps the process group
}

// Executor configuration deliberately does not load the web server's .env or secrets.
func LoadSocketConfig(getenv func(string) string) (SocketConfig, error) {
	c := SocketConfig{SocketPath: "./data/executor.sock", DokkuBin: "/usr/bin/dokku", AuditLogPath: "./data/executor-audit.log", SocketMode: 0660, SocketGID: -1}
	for key, dest := range map[string]*string{"EXECUTOR_SOCKET": &c.SocketPath, "DOKKU_BIN": &c.DokkuBin, "EXECUTOR_AUDIT_LOG": &c.AuditLogPath} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			*dest = v
		}
	}
	if v := getenv("EXECUTOR_SOCKET_MODE"); v != "" {
		n, err := strconv.ParseUint(v, 8, 32)
		if err != nil {
			return c, fmt.Errorf("invalid EXECUTOR_SOCKET_MODE")
		}
		c.SocketMode = os.FileMode(n)
	}
	if v := getenv("EXECUTOR_SOCKET_GID"); v != "" {
		n, err := strconv.ParseUint(v, 10, 31)
		if err != nil {
			return c, fmt.Errorf("invalid EXECUTOR_SOCKET_GID")
		}
		c.SocketGID = int(n)
	}
	return c, c.validate()
}

func (c SocketConfig) validate() error {
	if !regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`).MatchString(c.DokkuBin) {
		return fmt.Errorf("DOKKU_BIN must be an absolute binary path")
	}
	if c.SocketPath == "" || c.SocketMode & ^os.FileMode(0770) != 0 || c.SocketMode&0600 != 0600 {
		return fmt.Errorf("socket mode must grant owner rw and no access to other users")
	}
	if c.SocketGID < -1 {
		return fmt.Errorf("invalid socket group")
	}
	return nil
}

type socketRunner interface {
	RunContext(context.Context, RunSpec) ExecResult
	Stream(StreamSpec, StreamHandlers) StreamHandle
}

type SocketServer struct {
	listener    *net.UnixListener
	cancel      context.CancelFunc
	done        chan struct{}
	once        sync.Once
	mu          sync.Mutex
	connections map[net.Conn]struct{}
	workers     sync.WaitGroup
	slots       chan struct{}
	runner      socketRunner
	audit       *json.Encoder
	auditMu     sync.Mutex
	auditFile   *os.File
}

func StartSocketServer(c SocketConfig) (*SocketServer, error) {
	return startSocketServer(c, NewRunner(c.DokkuBin), nil)
}

func startSocketServer(c SocketConfig, runner socketRunner, audit io.Writer) (*SocketServer, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(c.SocketPath), 0750); err != nil {
		return nil, err
	}
	dir, err := os.Stat(filepath.Dir(c.SocketPath))
	if err != nil {
		return nil, err
	}
	if dir.Mode().Perm()&0007 != 0 {
		return nil, fmt.Errorf("executor socket directory must not be accessible to other users")
	}
	if info, err := os.Lstat(c.SocketPath); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("socket path exists and is not a socket")
		}
		conn, probeErr := net.DialTimeout("unix", c.SocketPath, time.Second)
		if probeErr == nil {
			conn.Close()
			return nil, fmt.Errorf("another executor is listening")
		}
		// Do not unlink sockets whose liveness cannot be established (e.g. permission denied).
		if !errors.Is(probeErr, os.ErrNotExist) && !isRefused(probeErr) {
			return nil, fmt.Errorf("cannot verify stale socket: %w", probeErr)
		}
		if err := os.Remove(c.SocketPath); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	s := &SocketServer{done: make(chan struct{}), connections: map[net.Conn]struct{}{}, slots: make(chan struct{}, maxInFlight), runner: runner}
	if audit == nil {
		audit = os.Stdout
		if c.AuditLogPath != "-" {
			if err := os.MkdirAll(filepath.Dir(c.AuditLogPath), 0750); err != nil {
				return nil, err
			}
			f, err := openAuditFile(c.AuditLogPath)
			if err != nil {
				return nil, err
			}
			s.auditFile = f
			audit = io.MultiWriter(os.Stdout, f)
		}
	}
	s.audit = json.NewEncoder(audit)
	// Bind under a restrictive umask so the socket is never temporarily world accessible.
	listener, err := listenRestricted(c.SocketPath)
	if err != nil {
		if s.auditFile != nil {
			s.auditFile.Close()
		}
		return nil, err
	}
	s.listener = listener
	fail := func(err error) (*SocketServer, error) {
		listener.Close()
		if s.auditFile != nil {
			s.auditFile.Close()
		}
		return nil, err
	}
	if c.SocketGID >= 0 {
		if err := os.Chown(c.SocketPath, -1, c.SocketGID); err != nil {
			return fail(err)
		}
	}
	if err := os.Chmod(c.SocketPath, c.SocketMode); err != nil {
		return fail(err)
	}
	info, err := os.Lstat(c.SocketPath)
	if err != nil {
		return fail(err)
	}
	if info.Mode().Perm() != c.SocketMode {
		return fail(fmt.Errorf("unsafe socket permissions"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.accept(ctx)
	return s, nil
}

func (s *SocketServer) accept(ctx context.Context) {
	defer close(s.done)
	for {
		conn, err := s.listener.AcceptUnix()
		if err != nil {
			return
		}
		s.mu.Lock()
		if len(s.connections) >= maxInFlight*2 {
			s.mu.Unlock()
			conn.Close()
			continue
		}
		s.connections[conn] = struct{}{}
		s.workers.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.workers.Done()
			defer func() { conn.Close(); s.mu.Lock(); delete(s.connections, conn); s.mu.Unlock() }()
			s.handle(ctx, conn)
		}()
	}
}

func (s *SocketServer) Close() {
	s.once.Do(func() {
		s.cancel()
		s.listener.Close()
		<-s.done // no further workers can be added
		s.mu.Lock()
		for conn := range s.connections {
			conn.Close()
		}
		s.mu.Unlock()
		s.workers.Wait()
		if s.auditFile != nil {
			s.auditFile.Close()
		}
	})
}

var labelUnsafe = regexp.MustCompile(`[^A-Za-z0-9@._:+\- ]`)
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func cleanLabel(v string, max int) string {
	if len(v) > max {
		v = v[:max]
	}
	return labelUnsafe.ReplaceAllString(v, "?")
}

func (s *SocketServer) handle(parent context.Context, conn net.Conn) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var writeMu sync.Mutex
	send := func(frame any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := json.NewEncoder(conn).Encode(frame); err != nil {
			cancel()
		}
	}
	id, op, actor := security.NewID(), "unknown", ""
	started := time.Now()
	record := func(outcome string, built *BuiltOperation, result *ExecResult, end *StreamEnd) {
		entry := map[string]any{"ts": time.Now().UTC().Format(time.RFC3339Nano), "requestId": id, "op": cleanLabel(op, 64), "actor": actor, "result": outcome, "peer": "unverified", "durationMs": time.Since(started).Milliseconds()}
		if built != nil {
			entry["params"] = built.Spec.Describe(built.Args)
			entry["mutating"] = built.Spec.Mutating
			entry["binary"] = built.Binary
		}
		if result != nil {
			entry["exitCode"] = result.ExitCode
			entry["durationMs"] = result.DurationMs
		}
		if end != nil {
			entry["exitCode"] = end.ExitCode
			entry["reason"] = end.Reason
		}
		s.auditMu.Lock()
		defer s.auditMu.Unlock()
		if err := s.audit.Encode(entry); err != nil {
			log.Print("executor audit write failed")
		}
	}
	reject := func(code, message string) {
		send(map[string]any{"requestId": id, "type": "error", "code": code, "message": message})
		record("rejected", nil, nil, nil)
	}
	_ = conn.SetReadDeadline(time.Now().Add(requestIdle))
	reader := bufio.NewReader(io.LimitReader(conn, maxRequestBytes+1))
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(line)+len(part) > maxRequestBytes {
			reject("VALIDATION", "request too large")
			return
		}
		line = append(line, part...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			reject("VALIDATION", "incomplete request")
			return
		}
		break
	}
	_ = conn.SetReadDeadline(time.Time{})
	var req *struct {
		RequestID string         `json:"requestId"`
		Op        string         `json:"op"`
		Args      map[string]any `json:"args"`
		Actor     string         `json:"actor"`
	}
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req == nil {
		reject("VALIDATION", "malformed request")
		return
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		reject("VALIDATION", "malformed request")
		return
	}
	// The former executor allowed omitted/null args for no-argument operations.
	if req.Args == nil {
		req.Args = map[string]any{}
	}
	if requestIDPattern.MatchString(req.RequestID) {
		id = req.RequestID
	}
	op, actor = req.Op, cleanLabel(req.Actor, 100)
	if _, ok := Operations[op]; !ok {
		reject("NOT_ALLOWED", "operation not allowed")
		return
	}
	built, err := BuildOperation(op, req.Args)
	if err != nil {
		reject("VALIDATION", "invalid operation arguments")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		reject("BUSY", "executor is busy")
		return
	}
	// A client disconnect (or a second request) cancels its work. No request may supply argv.
	go func() { _, _ = reader.ReadByte(); cancel() }()
	if built.Spec.Mode == ModeUnary {
		result := s.runner.RunContext(ctx, RunSpec{Privileged: built.Spec.Privileged, Argv: built.Argv, Timeout: built.Spec.Timeout, MaxBuffer: built.Spec.MaxBuffer, Binary: built.Binary})
		send(map[string]any{"requestId": id, "type": "result", "result": result})
		outcome := "failed"
		if result.Ok {
			outcome = "ok"
		}
		if result.TimedOut {
			outcome = "timeout"
		}
		record(outcome, &built, &result, nil)
		return
	}
	ended := make(chan StreamEnd, 1)
	handle := s.runner.Stream(StreamSpec{Privileged: built.Spec.Privileged, Argv: built.Argv, Timeout: built.Spec.Timeout, Binary: built.Binary}, StreamHandlers{
		OnData: func(chunk StreamChunk) {
			send(map[string]any{"requestId": id, "type": "data", "stream": chunk.Stream, "data": chunk.Data})
		},
		OnEnd: func(end StreamEnd) { ended <- end },
	})
	defer handle.Close()
	select {
	case end := <-ended:
		send(map[string]any{"requestId": id, "type": "end", "exitCode": end.ExitCode, "reason": end.Reason, "error": end.Error})
		record("stream-end", &built, nil, &end)
	case <-ctx.Done():
		handle.Close()
		end := StreamEnd{Reason: "closed"}
		record("stream-end", &built, nil, &end)
	}
}
