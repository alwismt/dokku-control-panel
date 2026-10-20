package ssh

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestPrivateKeyFormatsAuthenticate(t *testing.T) {
	for _, format := range []string{"ed25519", "rsa", "pem-rsa", "ecdsa"} {
		for _, passphrase := range []string{"", "  secret passphrase\t "} {
			name := format + "/plain"
			if passphrase != "" {
				name = format + "/protected"
			}
			t.Run(name, func(t *testing.T) {
				key, publicKey := testkit.PrivateKey(t, format, passphrase)
				port := testkit.SSHServerWithPublicKey(t, publicKey, func(_ string, ch ssh.Channel) {
					testkit.SSHExit(ch, 0)
				})
				target := Target{Host: "127.0.0.1", Port: port, Username: "test", PrivateKey: key, Passphrase: passphrase}
				result := runSSHCommand(context.Background(), target, "true", 5*time.Second, 1024)
				if !result.Ok {
					t.Fatalf("key authentication failed: %s", result.Stderr)
				}
				if passphrase == "" {
					if _, err := ParsePrivateKey(key, "unused optional passphrase"); err != nil {
						t.Fatal(err)
					}
					return
				}
				for _, supplied := range []string{"", "wrong-passphrase", strings.TrimSpace(passphrase)} {
					target.Passphrase = supplied
					if _, err := dialSSH(context.Background(), target); err == nil {
						t.Fatal("unlocked key with missing or incorrect passphrase")
					} else if strings.Contains(err.Error(), passphrase) || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "wrong-passphrase") {
						t.Fatal("credential leaked in error")
					}
				}
			})
		}
	}
}

func TestPrivateKeyRejectsInvalidContents(t *testing.T) {
	_, publicKey := testkit.PrivateKey(t, "ed25519", "")
	for _, key := range []string{"", "private-data-that-must-not-leak", string(ssh.MarshalAuthorizedKey(publicKey)), "-----BEGIN OPENSSH PRIVATE KEY-----\ninvalid\n-----END OPENSSH PRIVATE KEY-----", strings.Repeat("x", MaxPrivateKeyBytes+1)} {
		if _, err := ParsePrivateKey(key, "private-passphrase-that-must-not-leak"); err == nil {
			t.Fatal("invalid private key accepted")
		} else if strings.Contains(err.Error(), "must-not-leak") {
			t.Fatal("credential leaked in error")
		}
	}
}

func TestPassphraseChangesPoolIdentityAndStaysPrivate(t *testing.T) {
	target := Target{PrivateKey: "private-key-value", Passphrase: "passphrase-value", Password: "password-value"}
	before := targetFingerprint(target)
	target.Passphrase = "changed-passphrase-value"
	if before == targetFingerprint(target) {
		t.Fatal("changed passphrase reused connection identity")
	}
	data, err := json.Marshal(target)
	if err != nil || strings.Contains(string(data), "value") {
		t.Fatal("target exposed credentials")
	}
}
