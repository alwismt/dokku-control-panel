package ssh

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSHManager owns transports. Each lease owns only its session/channel.
type SSHManager struct {
	mu                                       sync.Mutex
	entries                                  map[string]*sshEntry
	ctx                                      context.Context
	cancel                                   context.CancelFunc
	dial                                     func(context.Context, Target) (*ssh.Client, error)
	keepalive, heartbeatTimeout, idleTimeout time.Duration
	closed                                   bool
	detectTimeout                            time.Duration
	maxSessions                              int
}
type sshEntry struct {
	fingerprint   [32]byte
	ready         chan struct{}
	client        *ssh.Client
	err           error
	ctx           context.Context
	cancel        context.CancelFunc
	slots, logs   chan struct{}
	active        int
	lastUsed      time.Time
	retired       bool
	mode          CommandMode
	statsMu       sync.Mutex
	waiting       int
	lastQueueWait time.Duration
}

// SessionStats describes current SSH command-channel pressure for one connection.
type SessionStats struct {
	Limit           int   `json:"limit"`
	Active          int   `json:"active"`
	Waiting         int   `json:"waiting"`
	LastQueueWaitMs int64 `json:"lastQueueWaitMs"`
}

func NewSSHManager(limits ...int) *SSHManager {
	maxSessions := 10
	if len(limits) > 0 && limits[0] >= 1 && limits[0] <= 10 {
		maxSessions = limits[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &SSHManager{entries: map[string]*sshEntry{}, ctx: ctx, cancel: cancel, dial: dialSSH, keepalive: 30 * time.Second, heartbeatTimeout: 10 * time.Second, idleTimeout: 5 * time.Minute, detectTimeout: 5 * time.Second, maxSessions: maxSessions}
}

// SessionStats returns a snapshot for an established SSH connection without exposing credentials.
func (m *SSHManager) SessionStats(id string) SessionStats {
	m.mu.Lock()
	e := m.entries[id]
	limit := m.maxSessions
	if e == nil {
		m.mu.Unlock()
		return SessionStats{Limit: limit}
	}
	active := e.active
	m.mu.Unlock()

	e.statsMu.Lock()
	defer e.statsMu.Unlock()
	return SessionStats{Limit: limit, Active: active, Waiting: e.waiting, LastQueueWaitMs: e.lastQueueWait.Milliseconds()}
}
func targetFingerprint(target Target) [32]byte {
	b, _ := json.Marshal([]any{target.Host, target.Port, target.Username, target.Password, target.PrivateKey, target.Passphrase, target.Identity, target.DetectCommandMode})
	return sha256.Sum256(b)
}
func (m *SSHManager) entry(id string, target Target) (*sshEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, fmt.Errorf("SSH manager is closed")
	}
	fp := targetFingerprint(target)
	if e := m.entries[id]; e != nil && e.fingerprint == fp {
		return e, nil
	}
	if old := m.entries[id]; old != nil {
		old.retired = true
		if old.active == 0 {
			old.cancel()
			if old.client != nil {
				old.client.Close()
			}
		}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	e := &sshEntry{fingerprint: fp, ready: make(chan struct{}), ctx: ctx, cancel: cancel, slots: make(chan struct{}, m.maxSessions), logs: make(chan struct{}, 2), lastUsed: time.Now()}
	m.entries[id] = e
	go func() {
		client, err := m.dial(ctx, target)
		mode := ShellMode
		if err == nil && target.DetectCommandMode {
			// Detection completes before publishing the connection, so concurrent callers
			// share it and no operation can race with a probe or exceed session limits.
			mode, err = detectCommandMode(ctx, client, m.detectTimeout)
		}
		m.mu.Lock()
		e.client, e.err, e.mode = client, err, mode
		if err != nil || e.ctx.Err() != nil {
			if m.entries[id] == e {
				delete(m.entries, id)
			}
			if client != nil {
				client.Close()
			}
			e.cancel()
		}
		close(e.ready)
		m.mu.Unlock()
		if err != nil || e.ctx.Err() != nil {
			return
		}
		stop := context.AfterFunc(ctx, func() { client.Close() })
		go func() { _ = client.Wait(); stop(); m.drop(id, e) }()
		m.maintain(id, e)
	}()
	return e, nil
}
func (m *SSHManager) drop(id string, e *sshEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries[id] == e {
		delete(m.entries, id)
	}
	e.retired = true
	e.cancel()
	if e.client != nil {
		e.client.Close()
	}
}
func (m *SSHManager) maintain(id string, e *sshEntry) {
	ticker := time.NewTicker(m.keepalive)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			m.mu.Lock()
			idle := e.active == 0 && time.Since(e.lastUsed) >= m.idleTimeout
			m.mu.Unlock()
			if idle {
				m.mu.Lock()
				if e.active == 0 && time.Since(e.lastUsed) >= m.idleTimeout {
					if m.entries[id] == e {
						delete(m.entries, id)
					}
					e.retired = true
					e.cancel()
					e.client.Close()
					m.mu.Unlock()
					return
				}
				m.mu.Unlock()
			}
			reply := make(chan error, 1)
			go func() { _, _, err := e.client.SendRequest("keepalive@openssh.com", true, nil); reply <- err }()
			timer := time.NewTimer(m.heartbeatTimeout)
			select {
			case err := <-reply:
				timer.Stop()
				if err != nil {
					m.drop(id, e)
					return
				}
			case <-timer.C:
				m.drop(id, e)
				return
			case <-e.ctx.Done():
				timer.Stop()
				return
			}
		}
	}
}
func takeSlot(ctx context.Context, e *sshEntry, slots chan struct{}) error {
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-e.ctx.Done():
		return fmt.Errorf("SSH connection closed")
	}
}
func (m *SSHManager) session(ctx context.Context, id string, target Target, continuous bool) (*ssh.Session, func(), error) {
	session, _, release, err := m.sessionEntry(ctx, id, target, continuous)
	return session, release, err
}
func (m *SSHManager) sessionEntry(ctx context.Context, id string, target Target, continuous bool) (*ssh.Session, *sshEntry, func(), error) {
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		e, err := m.entry(id, target)
		if err != nil {
			return nil, nil, nil, err
		}
		select {
		case <-ctx.Done():
			return nil, nil, nil, ctx.Err()
		case <-e.ready:
		}
		if e.err != nil {
			return nil, nil, nil, e.err
		}
		if continuous {
			if err := takeSlot(ctx, e, e.logs); err != nil {
				if ctx.Err() != nil {
					return nil, nil, nil, ctx.Err()
				}
				continue
			}
		}
		if err := takeCommandSlot(ctx, e); err != nil {
			if continuous {
				<-e.logs
			}
			if ctx.Err() != nil {
				return nil, nil, nil, ctx.Err()
			}
			continue
		}
		m.mu.Lock()
		e.active++
		m.mu.Unlock()
		release := sync.OnceFunc(func() {
			<-e.slots
			if continuous {
				<-e.logs
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			e.active--
			e.lastUsed = time.Now()
			if e.retired && e.active == 0 {
				e.cancel()
				if e.client != nil {
					e.client.Close()
				}
			}
		})
		type opened struct {
			session *ssh.Session
			err     error
		}
		result := make(chan opened)
		go func() {
			s, err := e.client.NewSession()
			select {
			case result <- opened{s, err}:
			case <-ctx.Done():
				if s != nil {
					s.Close()
				}
				release()
			}
		}()
		select {
		case <-ctx.Done():
			return nil, nil, nil, ctx.Err()
		case r := <-result:
			if r.err == nil {
				stop := context.AfterFunc(ctx, func() { r.session.Close() })
				return r.session, e, sync.OnceFunc(func() { stop(); r.session.Close(); release() }), nil
			}
			release()
			var rejected *ssh.OpenChannelError
			if errors.As(r.err, &rejected) {
				return nil, nil, nil, r.err
			}
			m.drop(id, e)
			if attempt == 1 {
				return nil, nil, nil, r.err
			}
		}
	}
	return nil, nil, nil, fmt.Errorf("SSH session unavailable")
}

func takeCommandSlot(ctx context.Context, e *sshEntry) error {
	started := time.Now()
	select {
	case e.slots <- struct{}{}:
		e.statsMu.Lock()
		e.lastQueueWait = time.Since(started)
		e.statsMu.Unlock()
		return nil
	default:
	}
	e.statsMu.Lock()
	e.waiting++
	e.statsMu.Unlock()
	defer func() {
		e.statsMu.Lock()
		e.waiting--
		e.statsMu.Unlock()
	}()
	select {
	case e.slots <- struct{}{}:
		e.statsMu.Lock()
		e.lastQueueWait = time.Since(started)
		e.statsMu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-e.ctx.Done():
		return fmt.Errorf("SSH connection closed")
	}
}
func (m *SSHManager) Forget(id string) {
	m.mu.Lock()
	e := m.entries[id]
	m.mu.Unlock()
	if e != nil {
		m.drop(id, e)
	}
}
func (m *SSHManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	m.cancel()
	for id, e := range m.entries {
		e.cancel()
		if e.client != nil {
			e.client.Close()
		}
		delete(m.entries, id)
	}
}
