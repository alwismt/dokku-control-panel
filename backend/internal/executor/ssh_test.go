package executor

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"golang.org/x/crypto/ssh"
)

func sshTestTarget(t *testing.T, run func(string, ssh.Channel), connected ...func()) SSHTarget {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
		if string(pass) != "test" {
			return nil, fmt.Errorf("bad password")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var conns sync.Map
	t.Cleanup(func() { listener.Close(); conns.Range(func(k, v any) bool { k.(net.Conn).Close(); return true }) })
	go func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			conns.Store(raw, true)
			go func() {
				defer conns.Delete(raw)
				defer raw.Close()
				conn, chans, reqs, err := ssh.NewServerConn(raw, cfg)
				if err != nil {
					return
				}
				defer conn.Close()
				for _, f := range connected {
					f()
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					c, requests, err := ch.Accept()
					if err != nil {
						return
					}
					go func() {
						defer c.Close()
						for req := range requests {
							if req.Type != "exec" {
								req.Reply(false, nil)
								continue
							}
							var payload struct{ Command string }
							ssh.Unmarshal(req.Payload, &payload)
							req.Reply(true, nil)
							run(payload.Command, c)
							return
						}
					}()
				}
			}()
		}
	}()
	addr := listener.Addr().(*net.TCPAddr)
	return SSHTarget{Host: "127.0.0.1", Port: addr.Port, Username: "test", Password: "test", DokkuBin: "/custom/dokku"}
}
func sshExit(ch ssh.Channel, code uint32) {
	ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{code}))
}

func TestRemoteSelectionBypassesFixturesAndMissingLocalSocket(t *testing.T) {
	commands := make(chan string, 4)
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		commands <- command
		io.WriteString(ch, "remote output\n")
		io.WriteString(ch.Stderr(), "remote diagnostic\n")
		sshExit(ch, 0)
	})
	e := New(config.Config{UseFixtures: true, ExecutorSocket: filepath.Join(t.TempDir(), "missing.sock")})
	e.ResolveTarget = func(ctx context.Context, id string) (SSHTarget, error) {
		if id != "remote" {
			t.Errorf("wrong server %s", id)
		}
		return target, nil
	}
	if e.Mode("remote") != "ssh" || e.Mode("local") != "fixtures" {
		t.Fatal("wrong transport precedence")
	}
	res, err := e.Execute(context.Background(), "version", map[string]any{}, RequestMeta{ServerID: "remote"})
	if err != nil || !res.Ok || res.Stdout != "remote output\n" || res.Stderr != "remote diagnostic\n" {
		t.Fatalf("result %#v, %v", res, err)
	}
	if got := <-commands; got != "/custom/dokku version" {
		t.Fatal(got)
	}
	end := make(chan StreamEnd, 1)
	h, err := e.OpenStream("apps.create", map[string]any{"app": "demo"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }}, RequestMeta{ServerID: "remote"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	select {
	case result := <-end:
		if result.Reason != "exit" || result.ExitCode == nil || *result.ExitCode != 0 {
			t.Fatal(result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream stuck")
	}
	if got := <-commands; got != "/custom/dokku apps:create demo" {
		t.Fatal(got)
	}
}
func TestSSHResultsAndTimeouts(t *testing.T) {
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		switch command {
		case "slow":
			time.Sleep(300 * time.Millisecond)
			io.WriteString(ch, "last output\n")
			sshExit(ch, 0)
		case "fail":
			io.WriteString(ch.Stderr(), "permission denied\n")
			sshExit(ch, 7)
		case "large":
			io.WriteString(ch, strings.Repeat("x", 4096))
			sshExit(ch, 0)
		default:
			time.Sleep(time.Second)
		}
	})
	failed := RunSSHCommand(context.Background(), target, "fail", time.Second, 1024)
	if failed.Ok || failed.ExitCode == nil || *failed.ExitCode != 7 || !strings.Contains(failed.Stderr, "permission denied") {
		t.Fatal(failed)
	}
	large := RunSSHCommand(context.Background(), target, "large", time.Second, 128)
	if large.Ok || !large.Truncated || len(large.Stdout) != 128 {
		t.Fatal(large)
	}
	timed := RunSSHCommand(context.Background(), target, "hang", 40*time.Millisecond, 1024)
	if timed.Ok || !timed.TimedOut {
		t.Fatal(timed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := RunSSHCommand(ctx, target, "hang", time.Second, 1024)
	if canceled.Ok {
		t.Fatal("ignored cancellation")
	}
	target.Password = "wrong"
	denied := RunSSHCommand(context.Background(), target, "fail", time.Second, 1024)
	if denied.Ok || !strings.Contains(denied.Stderr, "SSH session failed") {
		t.Fatal(denied)
	}
}
func TestSSHStreamDrainsBeforeEndAndClosesOnce(t *testing.T) {
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		time.Sleep(300 * time.Millisecond)
		io.WriteString(ch, "final output\n")
		sshExit(ch, 9)
	})
	var mu sync.Mutex
	output := ""
	ends := make(chan StreamEnd, 2)
	h := StreamSSH(target, StreamSpec{Argv: []string{"slow"}, Timeout: time.Second}, StreamHandlers{OnData: func(c StreamChunk) { mu.Lock(); output += c.Data; mu.Unlock() }, OnEnd: func(e StreamEnd) { ends <- e }})
	select {
	case e := <-ends:
		t.Fatalf("premature end: %#v", e)
	case <-time.After(220 * time.Millisecond):
	}
	select {
	case e := <-ends:
		if e.ExitCode == nil || *e.ExitCode != 9 {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing end")
	}
	h.Close()
	h.Close()
	mu.Lock()
	defer mu.Unlock()
	if output != "final output\n" {
		t.Fatal(output)
	}
	select {
	case e := <-ends:
		t.Fatalf("duplicate end %#v", e)
	default:
	}
	ends = make(chan StreamEnd, 2)
	h = StreamSSH(target, StreamSpec{Timeout: 30 * time.Millisecond}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { ends <- e }})
	if e := <-ends; e.Reason != "timeout" {
		t.Fatal(e)
	}
	h.Close()
}
func TestSocketDisconnectAlwaysEndsStream(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dokku-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "executor.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			buf := make([]byte, 1024)
			conn.Read(buf)
			io.WriteString(conn, "{\"type\":\"data\",\"stream\":\"stderr\",\"data\":\"failure\"}\n")
		}
	}()
	e := New(config.Config{ExecutorSocket: path})
	end := make(chan StreamEnd, 2)
	h, err := e.OpenStream("apps.create", map[string]any{"app": "demo"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }}, RequestMeta{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-end:
		if result.Reason != "error" || !strings.Contains(result.Error, "disconnected") {
			t.Fatal(result)
		}
	case <-time.After(time.Second):
		t.Fatal("missing end")
	}
	h.Close()
	h.Close()
}
