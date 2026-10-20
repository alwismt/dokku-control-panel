package testkit

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

func SSHServer(t *testing.T, run func(string, ssh.Channel), connected ...func()) int {
	return sshServer(t, run, nil, true, connected...)
}

// RawSSHServer leaves detection probes to the handler, for restricted/failed endpoints.
func RawSSHServer(t *testing.T, run func(string, ssh.Channel), connected ...func()) int {
	return sshServer(t, run, nil, false, connected...)
}

// SSHServerWithPublicKey authenticates only the supplied public key (or the test password).
func SSHServerWithPublicKey(t *testing.T, key ssh.PublicKey, run func(string, ssh.Channel), connected ...func()) int {
	return sshServer(t, run, key, true, connected...)
}

func sshServer(t *testing.T, run func(string, ssh.Channel), publicKey ssh.PublicKey, shell bool, connected ...func()) int {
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
	if publicKey != nil {
		cfg.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(key.Marshal(), publicKey.Marshal()) {
				return nil, fmt.Errorf("bad public key")
			}
			return nil, nil
		}
	}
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
							// Normal simulator endpoints provide a shell. Keep detection out of
							// application command handlers and their operation-count assertions.
							if shell && payload.Command == "/bin/sh -c 'printf %s dokku-control-panel-shell-probe'" {
								io.WriteString(c, "dokku-control-panel-shell-probe")
								SSHExit(c, 0)
								return
							}
							run(payload.Command, c)
							return
						}
					}()
				}
			}()
		}
	}()
	addr := listener.Addr().(*net.TCPAddr)
	return addr.Port
}
func SSHExit(ch ssh.Channel, code uint32) {
	ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{code}))
}
