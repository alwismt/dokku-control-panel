package ssh

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func sshTestTarget(t *testing.T, run func(string, ssh.Channel), connected ...func()) Target {
	return Target{Host: "127.0.0.1", Port: testkit.SSHServer(t, run, connected...), Username: "test", Password: "test", Identity: "/custom/dokku"}
}
func TestSSHResultsAndTimeouts(t *testing.T) {
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		switch command {
		case "slow":
			time.Sleep(300 * time.Millisecond)
			io.WriteString(ch, "last output\n")
			testkit.SSHExit(ch, 0)
		case "fail":
			io.WriteString(ch.Stderr(), "permission denied\n")
			testkit.SSHExit(ch, 7)
		case "large":
			io.WriteString(ch, strings.Repeat("x", 4096))
			testkit.SSHExit(ch, 0)
		default:
			time.Sleep(time.Second)
		}
	})
	failed := runSSHCommand(context.Background(), target, "fail", time.Second, 1024)
	if failed.Ok || failed.ExitCode == nil || *failed.ExitCode != 7 || !strings.Contains(failed.Stderr, "permission denied") {
		t.Fatal(failed)
	}
	large := runSSHCommand(context.Background(), target, "large", time.Second, 128)
	if large.Ok || !large.Truncated || len(large.Stdout) != 128 {
		t.Fatal(large)
	}
	timed := runSSHCommand(context.Background(), target, "hang", 40*time.Millisecond, 1024)
	if timed.Ok || !timed.TimedOut {
		t.Fatal(timed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := runSSHCommand(ctx, target, "hang", time.Second, 1024)
	if canceled.Ok {
		t.Fatal("ignored cancellation")
	}
	target.Password = "wrong"
	denied := runSSHCommand(context.Background(), target, "fail", time.Second, 1024)
	if denied.Ok || !strings.Contains(denied.Stderr, "SSH session failed") {
		t.Fatal(denied)
	}
}
func TestSSHStreamDrainsBeforeEndAndClosesOnce(t *testing.T) {
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		time.Sleep(300 * time.Millisecond)
		io.WriteString(ch, "final output\n")
		testkit.SSHExit(ch, 9)
	})
	var mu sync.Mutex
	output := ""
	ends := make(chan StreamEnd, 2)
	m := NewSSHManager()
	defer m.Close()
	h := m.Stream("standalone", target, "/custom/dokku slow", time.Second, StreamHandlers{OnData: func(c StreamChunk) { mu.Lock(); output += c.Data; mu.Unlock() }, OnEnd: func(e StreamEnd) { ends <- e }}, false)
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
	h = m.Stream("standalone", target, "/custom/dokku", 30*time.Millisecond, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { ends <- e }}, false)
	if e := <-ends; e.Reason != "timeout" {
		t.Fatal(e)
	}
	h.Close()
}
func runSSHCommand(ctx context.Context, target Target, command string, timeout time.Duration, max int) ExecResult {
	m := NewSSHManager()
	defer m.Close()
	return m.Run(ctx, "standalone", target, command, timeout, max)
}
