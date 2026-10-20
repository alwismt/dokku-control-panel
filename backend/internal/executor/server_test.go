package executor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type testRunner struct {
	run    func(context.Context, RunSpec) ExecResult
	stream func(StreamSpec, StreamHandlers) StreamHandle
}

func (r testRunner) RunContext(ctx context.Context, s RunSpec) ExecResult {
	if r.run != nil {
		return r.run(ctx, s)
	}
	return ExecResult{Ok: true, ExitCode: intPtr(0), Stdout: strings.Join(s.Argv, " ")}
}
func (r testRunner) Stream(s StreamSpec, h StreamHandlers) StreamHandle {
	if r.stream != nil {
		return r.stream(s, h)
	}
	go func() {
		h.OnData(StreamChunk{Stream: "stdout", Data: "hello"})
		h.OnEnd(StreamEnd{Reason: "exit", ExitCode: intPtr(0)})
	}()
	return closeHandle(func() {})
}
func socketTestServer(t *testing.T, runner socketRunner, audit io.Writer) (*SocketServer, string) {
	t.Helper()
	// macOS limits Unix socket paths to 104 bytes.
	dir, err := os.MkdirTemp("", "dpe-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	cfg, err := LoadSocketConfig(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	cfg.SocketPath = filepath.Join(dir, "e.sock")
	s, err := startSocketServer(cfg, runner, audit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, cfg.SocketPath
}
func socketRequest(t *testing.T, path string, req any) map[string]any {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err = json.NewEncoder(conn).Encode(req); err != nil {
		t.Fatal(err)
	}
	var frame map[string]any
	if err = json.NewDecoder(conn).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	return frame
}
func request(op string, args map[string]any) map[string]any {
	return map[string]any{"op": op, "args": args, "requestId": "test-request", "actor": "admin@example.test"}
}

func TestSocketConfigIndependentAndPermissions(t *testing.T) {
	cfg, err := LoadSocketConfig(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SocketMode != 0660 || cfg.SocketGID != -1 {
		t.Fatal(cfg)
	}
	for key, values := range map[string][]string{"EXECUTOR_SOCKET_MODE": {"777", "666", "4660", "no", "-1"}, "EXECUTOR_SOCKET_GID": {"-1", "x"}, "DOKKU_BIN": {"dokku", "/usr/bin/dokku;id"}} {
		for _, value := range values {
			_, err := LoadSocketConfig(func(k string) string {
				if k == key {
					return value
				}
				return ""
			})
			if err == nil {
				t.Fatalf("accepted %s=%s", key, value)
			}
		}
	}
	_, path := socketTestServer(t, testRunner{}, io.Discard)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0660 {
		t.Fatalf("socket permissions: %v %v", info, err)
	}
}
func TestSocketProtocolAndAudit(t *testing.T) {
	var audit bytes.Buffer
	s, path := socketTestServer(t, testRunner{}, &audit)
	secret := "S3CR3T-VALUE-123"
	frame := socketRequest(t, path, request("config.set", map[string]any{"app": "web", "vars": map[string]any{"API_KEY": secret}}))
	if frame["type"] != "result" || frame["result"].(map[string]any)["ok"] != true {
		t.Fatal(frame)
	}
	if frame := socketRequest(t, path, map[string]any{"op": "version"}); frame["type"] != "result" {
		t.Fatal(frame)
	}
	for _, tc := range []struct {
		op, code string
		args     map[string]any
	}{{"run", "NOT_ALLOWED", map[string]any{}}, {"apps.destroy", "VALIDATION", map[string]any{"app": "--force"}}, {"apps.exists", "VALIDATION", map[string]any{"app": "web", "extra": 1}}} {
		frame = socketRequest(t, path, request(tc.op, tc.args))
		if frame["code"] != tc.code {
			t.Fatal(frame)
		}
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	json.NewEncoder(conn).Encode(request("logs.follow", map[string]any{"app": "web"}))
	dec := json.NewDecoder(conn)
	for _, kind := range []string{"data", "end"} {
		if err := dec.Decode(&frame); err != nil || frame["type"] != kind {
			t.Fatalf("%v %v", frame, err)
		}
	}
	conn.Close()
	s.Close()
	if strings.Contains(audit.String(), secret) || strings.Contains(audit.String(), "hello") {
		t.Fatal("audit leaked command output or env value")
	}
	if !strings.Contains(audit.String(), `"keys":["API_KEY"]`) {
		t.Fatal(audit.String())
	}
}
func TestSocketRejectsMalformedAndOversized(t *testing.T) {
	_, path := socketTestServer(t, testRunner{}, io.Discard)
	for _, payload := range []string{"not json\n", "null\n", "[]\n", `{"op":"version","args":{},"argv":["sh"]}` + "\n", `{"op":"version","args":{}} {}` + "\n", strings.Repeat("x", maxRequestBytes+1)} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		go func() { io.WriteString(conn, payload) }()
		var frame map[string]any
		err = json.NewDecoder(conn).Decode(&frame)
		conn.Close()
		if err != nil || frame["code"] != "VALIDATION" {
			t.Fatalf("malformed input: %v %v", frame, err)
		}
	}
}
func TestSocketBusyDisconnectAndShutdown(t *testing.T) {
	started := make(chan struct{}, maxInFlight)
	canceled := make(chan struct{}, maxInFlight)
	runner := testRunner{run: func(ctx context.Context, _ RunSpec) ExecResult {
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return ExecResult{}
	}}
	s, path := socketTestServer(t, runner, io.Discard)
	var conns []net.Conn
	for i := 0; i < maxInFlight; i++ {
		c, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		json.NewEncoder(c).Encode(request("version", map[string]any{}))
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("runner not started")
		}
	}
	frame := socketRequest(t, path, request("version", map[string]any{}))
	if frame["code"] != "BUSY" {
		t.Fatal(frame)
	}
	conns[0].Close()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("disconnect did not cancel unary command")
	}
	s.Close()
	for _, c := range conns {
		c.Close()
	}
	for i := 1; i < maxInFlight; i++ {
		select {
		case <-canceled:
		case <-time.After(time.Second):
			t.Fatal("shutdown did not cancel unary command")
		}
	}
}
func TestSocketStreamDisconnectCancels(t *testing.T) {
	closed := make(chan struct{})
	runner := testRunner{stream: func(_ StreamSpec, h StreamHandlers) StreamHandle {
		h.OnData(StreamChunk{Stream: "stdout", Data: "ready"})
		var once sync.Once
		return closeHandle(func() { once.Do(func() { close(closed); h.OnEnd(StreamEnd{Reason: "closed"}) }) })
	}}
	_, path := socketTestServer(t, runner, io.Discard)
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	json.NewEncoder(c).Encode(request("logs.follow", map[string]any{"app": "web"}))
	if _, err := bufio.NewReader(c).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("disconnect did not close stream")
	}
}
func TestSocketPathSafety(t *testing.T) {
	_, path := socketTestServer(t, testRunner{}, io.Discard)
	cfg, _ := LoadSocketConfig(func(string) string { return "" })
	cfg.SocketPath = path
	if s, err := startSocketServer(cfg, testRunner{}, io.Discard); err == nil {
		s.Close()
		t.Fatal("replaced live socket")
	}
	path = filepath.Join(t.TempDir(), "regular")
	os.WriteFile(path, []byte("keep"), 0600)
	cfg.SocketPath = path
	if s, err := startSocketServer(cfg, testRunner{}, io.Discard); err == nil {
		s.Close()
		t.Fatal("replaced regular file")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "keep" {
		t.Fatal("modified regular file")
	}
	dir, err := os.MkdirTemp("", "dpe-stale-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	cfg.SocketPath = filepath.Join(dir, "e.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: cfg.SocketPath, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false)
	listener.Close()
	s, err := startSocketServer(cfg, testRunner{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}
func TestAllOperationsValidatedAndAuditSafe(t *testing.T) {
	samples := map[string]map[string]any{}
	for _, op := range []string{"version", "report", "plugin.list", "letsencrypt.renewal.add", "apps.list", "ps.report", "domains.report", "certs.report", "letsencrypt.list", "docker.version", "docker.ps", "docker.stats", "host.ss"} {
		samples[op] = map[string]any{}
	}
	for _, op := range []string{"apps.exists", "apps.create", "apps.destroy", "ps.scale.show", "ps.restart", "ps.stop", "ps.start", "ps.rebuild", "config.show", "logs.tail", "logs.follow", "letsencrypt.enable", "letsencrypt.disable", "nginx.show-config"} {
		samples[op] = map[string]any{"app": "web"}
	}
	for _, op := range []string{"plugin.install", "plugin.enable", "service.list"} {
		samples[op] = map[string]any{"plugin": "redis"}
	}
	for _, op := range []string{"service.create", "service.destroy", "service.info"} {
		samples[op] = map[string]any{"plugin": "redis", "name": "cache"}
	}
	for _, op := range []string{"service.link", "service.unlink"} {
		samples[op] = map[string]any{"plugin": "redis", "name": "cache", "app": "web"}
	}
	for _, op := range []string{"domains.add", "domains.remove", "domains.set"} {
		samples[op] = map[string]any{"app": "web", "domains": []any{"app.example.com"}}
	}
	for _, op := range []string{"docker.inspect", "docker.logs.tail", "docker.logs.follow"} {
		samples[op] = map[string]any{"container": "abc123def456"}
	}
	samples["config.get"] = map[string]any{"app": "web", "key": "API_KEY"}
	samples["config.set"] = map[string]any{"app": "web", "vars": map[string]any{"API_KEY": "a; $(id) `id` && x"}}
	samples["config.unset"] = map[string]any{"app": "web", "keys": []any{"API_KEY"}}
	samples["ps.scale.set"] = map[string]any{"app": "web", "scale": map[string]any{"web": float64(2)}}
	if len(samples) != len(Operations) {
		t.Fatalf("sample coverage: %d != %d", len(samples), len(Operations))
	}
	for op, args := range samples {
		t.Run(op, func(t *testing.T) {
			b, err := BuildOperation(op, args)
			if err != nil {
				t.Fatal(err)
			}
			// JSON is the actual socket boundary, including normalized Go collections.
			wire, _ := json.Marshal(b.Args)
			var decoded map[string]any
			json.Unmarshal(wire, &decoded)
			again, err := BuildOperation(op, decoded)
			if err != nil || !reflect.DeepEqual(b.Argv, again.Argv) {
				t.Fatalf("round trip: %v %v", again, err)
			}
			args["unexpected"] = true
			if _, err := BuildOperation(op, args); err == nil {
				t.Fatal("accepted extra field")
			}
			delete(args, "unexpected")
			audit, _ := json.Marshal(b.Spec.Describe(b.Args))
			if strings.Contains(string(audit), "$(id)") {
				t.Fatal("audit contains env value")
			}
		})
	}
	for _, args := range []map[string]any{{"app": "web", "lines": 1.5}, {"app": "web", "process": 42}, {"app": "web", "process": ""}, {"app": "--force"}} {
		if _, err := BuildOperation("logs.tail", args); err == nil {
			t.Fatalf("accepted %#v", args)
		}
	}
	for _, value := range []any{1.5, -1.0, 101.0, "2", nil} {
		if _, err := BuildOperation("ps.scale.set", map[string]any{"app": "web", "scale": map[string]any{"web": value}}); err == nil {
			t.Fatalf("accepted scale %v", value)
		}
	}
	for _, value := range []any{"false", 1, nil} {
		if _, err := BuildOperation("config.set", map[string]any{"app": "web", "vars": map[string]any{"FOO": "bar"}, "restart": value}); err == nil {
			t.Fatal("accepted non-boolean restart")
		}
	}
	for _, op := range []string{"run", "enter", "shell", "docker.exec", "docker.rm", "__proto__", "constructor", ""} {
		if _, err := BuildOperation(op, nil); err == nil {
			t.Fatal("accepted unknown op")
		}
	}
	for _, vars := range []map[string]any{{"DOKKU_FOO": "1"}, {"--key": "1"}, {"BAD KEY": "1"}, {"FOO": 123}} {
		if _, err := BuildOperation("config.set", map[string]any{"app": "web", "vars": vars}); err == nil {
			t.Fatal("accepted bad config")
		}
	}
}

func TestSocketInitialReadDeadline(t *testing.T) {
	_, path := socketTestServer(t, testRunner{}, io.Discard)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(requestIdle + 2*time.Second))
	io.WriteString(conn, `{"op":`)
	started := time.Now()
	var frame map[string]any
	if err := json.NewDecoder(conn).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if frame["code"] != "VALIDATION" || time.Since(started) < requestIdle-time.Second {
		t.Fatal("initial read deadline not enforced", frame)
	}
}
