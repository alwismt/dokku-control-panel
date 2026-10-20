package ssh

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestCommandModeSharedAndInvalidatedWithConnection(t *testing.T) {
	var probes atomic.Int32
	var restricted atomic.Bool
	port := testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
		switch command {
		case ShellProbeCommand:
			probes.Add(1)
			if restricted.Load() {
				testkit.SSHExit(ch, 1)
				return
			}
			io.WriteString(ch, shellProbeMarker)
		case "version":
			io.WriteString(ch, "dokku version 0.38.31\n")
		default:
			io.WriteString(ch, command)
		}
		testkit.SSHExit(ch, 0)
	})
	target := Target{Host: "127.0.0.1", Port: port, Username: "dokku", Password: "test", DetectCommandMode: true}
	m := NewSSHManager()
	defer m.Close()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if mode, err := m.CommandMode(context.Background(), "remote", target); err != nil || mode != ShellMode {
				t.Errorf("mode=%s err=%v", mode, err)
			}
		}()
	}
	wg.Wait()
	if probes.Load() != 1 {
		t.Fatal("concurrent callers repeated detection", probes.Load())
	}
	// A stale connection must not choose the command format for its replacement.
	m.mu.Lock()
	client := m.entries["remote"].client
	m.mu.Unlock()
	restricted.Store(true)
	client.Close()
	result, err := m.RunPrepared(context.Background(), "remote", target, func(mode CommandMode) (string, error) {
		if mode != DokkuMode {
			t.Errorf("reconnected command used stale mode %s", mode)
		}
		return "apps:list", nil
	}, 2*time.Second, 1024)
	if err != nil || !result.Ok || result.Stdout != "apps:list" || probes.Load() != 2 {
		t.Fatalf("reconnect failed: %#v %v probes=%d", result, err, probes.Load())
	}
	target.Passphrase = "changed-credential"
	if mode, err := m.CommandMode(context.Background(), "remote", target); err != nil || mode != DokkuMode || probes.Load() != 3 {
		t.Fatal("credential change retained detection", mode, err, probes.Load())
	}
	m.Forget("remote")
	if _, err := m.CommandMode(context.Background(), "remote", target); err != nil || probes.Load() != 4 {
		t.Fatal("forgotten connection retained detection", err, probes.Load())
	}
}

func TestDetectionFailureDoesNotDispatchOperations(t *testing.T) {
	for _, scenario := range []string{"unknown", "timeout", "oversized", "authentication"} {
		t.Run(scenario, func(t *testing.T) {
			var probes, versions, operations atomic.Int32
			port := testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
				switch command {
				case ShellProbeCommand:
					probes.Add(1)
					switch scenario {
					case "timeout":
						io.Copy(io.Discard, ch)
						return
					case "oversized":
						io.WriteString(ch, strings.Repeat("x", 20*1024))
					}
					testkit.SSHExit(ch, 1)
				case "version":
					versions.Add(1)
					io.WriteString(ch, "unrelated software 1.2.3\n")
					testkit.SSHExit(ch, 0)
				default:
					operations.Add(1)
					testkit.SSHExit(ch, 0)
				}
			})
			target := Target{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DetectCommandMode: true}
			if scenario == "authentication" {
				target.Password = "wrong"
			}
			m := NewSSHManager()
			defer m.Close()
			m.detectTimeout = 50 * time.Millisecond
			result, _ := m.RunPrepared(context.Background(), "remote", target, func(CommandMode) (string, error) {
				return "apps:create example", nil
			}, time.Second, 1024)
			if result.Ok || operations.Load() != 0 {
				t.Fatal("dispatched despite failed detection")
			}
			if scenario != "unknown" && versions.Load() != 0 {
				t.Fatal("retried detection after timeout, overflow, or authentication failure")
			}
		})
	}
}

func TestCancelDetectionWaiterDoesNotCancelOtherCallers(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var probes atomic.Int32
	port := testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
		if command != ShellProbeCommand {
			t.Errorf("unexpected detection command %q", command)
			testkit.SSHExit(ch, 1)
			return
		}
		if probes.Add(1) == 1 {
			close(started)
		}
		<-release
		io.WriteString(ch, shellProbeMarker)
		testkit.SSHExit(ch, 0)
	})
	target := Target{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DetectCommandMode: true}
	m := NewSSHManager()
	defer m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := make(chan error, 1)
	go func() { _, err := m.CommandMode(ctx, "remote", target); first <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("detection did not start")
	}
	cancel()
	if err := <-first; err != context.Canceled {
		t.Fatal("waiter ignored cancellation", err)
	}
	unblock()
	if mode, err := m.CommandMode(context.Background(), "remote", target); err != nil || mode != ShellMode || probes.Load() != 1 {
		t.Fatal("canceled waiter interrupted shared detection", mode, err, probes.Load())
	}
}
