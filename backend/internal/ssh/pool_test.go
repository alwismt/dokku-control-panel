package ssh

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestPoolSharesHandshakeAndIsolatesCancellation(t *testing.T) {
	var handshakes atomic.Int32
	started := make(chan struct{}, 1)
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		if command == "slow" {
			started <- struct{}{}
			time.Sleep(300 * time.Millisecond)
		}
		io.WriteString(ch, command)
		testkit.SSHExit(ch, 0)
	}, func() { handshakes.Add(1) })
	m := NewSSHManager()
	defer m.Close()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := m.Run(context.Background(), "server", target, "fast", time.Second, 1024)
			if !res.Ok {
				t.Errorf("command failed %#v", res)
			}
		}()
	}
	wg.Wait()
	if handshakes.Load() != 1 {
		t.Fatalf("got %d handshakes", handshakes.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan ExecResult, 1)
	go func() { done <- m.Run(ctx, "server", target, "slow", time.Second, 1024) }()
	<-started
	cancel()
	if res := <-done; res.Ok {
		t.Fatal("canceled command succeeded")
	}
	if res := m.Run(context.Background(), "server", target, "after", time.Second, 1024); !res.Ok {
		t.Fatalf("other session interrupted %#v", res)
	}
	if handshakes.Load() != 1 {
		t.Fatal("cancellation closed shared transport")
	}
	if res := m.Run(context.Background(), "other-server", target, "isolated", time.Second, 1024); !res.Ok {
		t.Fatal(res)
	}
	if handshakes.Load() != 2 {
		t.Fatal("different server reused transport")
	}
}
func TestPoolLimitsSessionsAndNeverReplaysDispatchedCommand(t *testing.T) {
	var running, peak, executions atomic.Int32
	release := make(chan struct{})
	target := sshTestTarget(t, func(command string, ch ssh.Channel) {
		executions.Add(1)
		if command == "disconnect" {
			ch.Close()
			return
		}
		n := running.Add(1)
		defer running.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		<-release
		testkit.SSHExit(ch, 0)
	})
	m := NewSSHManager()
	defer m.Close()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.Run(context.Background(), "server", target, "hold", 2*time.Second, 1024) }()
	}
	deadline := time.Now().Add(time.Second)
	for peak.Load() < 6 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if peak.Load() != 6 {
		t.Fatalf("session limit incorrect: %d", peak.Load())
	}
	close(release)
	wg.Wait()
	before := executions.Load()
	res := m.Run(context.Background(), "server", target, "disconnect", time.Second, 1024)
	if res.Ok || executions.Load() != before+1 {
		t.Fatal("dispatched command was replayed")
	}
}
func TestPoolReconfigurationIdleAndShutdown(t *testing.T) {
	var handshakes atomic.Int32
	target := sshTestTarget(t, func(command string, ch ssh.Channel) { testkit.SSHExit(ch, 0) }, func() { handshakes.Add(1) })
	m := NewSSHManager()
	m.keepalive = 10 * time.Millisecond
	m.idleTimeout = 30 * time.Millisecond
	m.heartbeatTimeout = 20 * time.Millisecond
	run := func() {
		t.Helper()
		if res := m.Run(context.Background(), "server", target, "true", time.Second, 1024); !res.Ok {
			t.Fatal(res)
		}
	}
	run()
	target.Identity = "/another/dokku"
	run()
	if handshakes.Load() != 2 {
		t.Fatal("configuration change retained stale transport")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		n := len(m.entries)
		m.mu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	run()
	if handshakes.Load() != 3 {
		t.Fatal("idle transport not replaced")
	}
	m.Forget("server")
	run()
	if handshakes.Load() != 4 {
		t.Fatal("removed server transport retained")
	}
	m.Close()
	res := m.Run(context.Background(), "server", target, "true", time.Second, 1024)
	if res.Ok || !strings.Contains(res.Stderr, "closed") {
		t.Fatal(res)
	}
}

func TestPoolReconnectsBeforeDispatchAndReservesLogSlots(t *testing.T) {
	var handshakes atomic.Int32
	target := sshTestTarget(t, func(command string, ch ssh.Channel) { testkit.SSHExit(ch, 0) }, func() { handshakes.Add(1) })
	m := NewSSHManager()
	defer m.Close()
	run := func() {
		t.Helper()
		if res := m.Run(context.Background(), "server", target, "true", time.Second, 1024); !res.Ok {
			t.Fatal(res)
		}
	}
	run()
	m.mu.Lock()
	client := m.entries["server"].client
	m.mu.Unlock()
	client.Close()
	run()
	if handshakes.Load() != 2 {
		t.Fatalf("did not reconnect: %d", handshakes.Load())
	}
	_, release1, err := m.session(context.Background(), "server", target, true)
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := m.session(context.Background(), "server", target, true)
	if err != nil {
		t.Fatal(err)
	}
	defer release2()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, release, err := m.session(ctx, "server", target, true); err == nil {
		release()
		t.Fatal("third log stream exceeded its limit")
	}
	run() // Two live log leases must leave capacity for normal commands.
}

func TestPoolSharedDialSurvivesOneCallerCancel(t *testing.T) {
	var handshakes atomic.Int32
	target := sshTestTarget(t, func(command string, ch ssh.Channel) { testkit.SSHExit(ch, 0) }, func() { handshakes.Add(1) })
	m := NewSSHManager()
	defer m.Close()
	started := make(chan struct{})
	ready := make(chan struct{})
	m.dial = func(ctx context.Context, target Target) (*ssh.Client, error) {
		close(started)
		select {
		case <-ready:
			return dialSSH(ctx, target)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan ExecResult, 1)
	second := make(chan ExecResult, 1)
	go func() { first <- m.Run(ctx, "server", target, "true", time.Second, 1024) }()
	<-started
	go func() { second <- m.Run(context.Background(), "server", target, "true", time.Second, 1024) }()
	cancel()
	if res := <-first; res.Ok {
		t.Fatal("canceled waiter succeeded")
	}
	close(ready)
	if res := <-second; !res.Ok {
		t.Fatal(res)
	}
	if handshakes.Load() != 1 {
		t.Fatal("concurrent callers did not share dial")
	}
}
