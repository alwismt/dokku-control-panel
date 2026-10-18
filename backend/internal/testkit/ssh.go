package testkit

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

func SSHServer(t *testing.T, run func(string, ssh.Channel), connected ...func()) int {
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
	return addr.Port
}
func SSHExit(ch ssh.Channel, code uint32) {
	ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{code}))
}
