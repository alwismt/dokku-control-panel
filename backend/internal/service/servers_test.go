package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestSavedKeyPassphraseEncryptedAndUsedForAuthentication(t *testing.T) {
	database := testkit.Database(t)
	ctx := context.Background()
	encryptionKey := strings.Repeat("encryption-key", 4)
	servers := NewServers(repo.NewServers(database), repo.NewActivity(database), encryptionKey)
	passphrase := "  passphrase with whitespace\t "
	key, publicKey := testkit.PrivateKey(t, "ed25519", passphrase)
	port := testkit.SSHServerWithPublicKey(t, publicKey, func(_ string, ch ssh.Channel) { testkit.SSHExit(ch, 0) })
	server, err := servers.Create(ctx, CreateServerInput{Name: "Remote", Host: "127.0.0.1", Port: port, Username: "test", AuthType: "privateKey", Secret: key, Passphrase: passphrase}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var keyCipher, passphraseCipher string
	if err := database.QueryRow(`SELECT secret_cipher, passphrase_cipher FROM servers WHERE id=?`, server.ID).Scan(&keyCipher, &passphraseCipher); err != nil {
		t.Fatal(err)
	}
	for cipher, expected := range map[string]string{keyCipher: key, passphraseCipher: passphrase} {
		if strings.Contains(cipher, expected) {
			t.Fatal("stored plaintext credentials")
		}
		if got, err := security.DecryptSecret(cipher, encryptionKey); err != nil || got != expected {
			t.Fatal("encrypted credential did not round trip")
		}
	}
	// Resolve through a new service instance to verify persistence, not transient state.
	reloaded := NewServers(repo.NewServers(database), repo.NewActivity(database), encryptionKey)
	exec := executor.New(config.Config{})
	defer exec.Close()
	exec.ResolveTarget = reloaded.SSHTarget
	result, err := exec.RunProbe(ctx, server.ID, "true", 5*time.Second, 1024)
	if err != nil || !result.Ok {
		t.Fatalf("saved credentials failed to authenticate: %v %s", err, result.Stderr)
	}
	target, err := reloaded.SSHTarget(ctx, server.ID)
	if err != nil || target.Passphrase != passphrase || target.PrivateKey != key {
		t.Fatal("saved key credentials changed")
	}
	list, err := reloaded.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal([]any{server, list, target})
	if err != nil || strings.Contains(string(data), "passphrase") || strings.Contains(string(data), "PRIVATE KEY") {
		t.Fatal("public records exposed credentials")
	}
	// A corrupted encrypted passphrase must not silently fall back to another credential.
	if _, err := database.Exec(`UPDATE servers SET passphrase_cipher='corrupt' WHERE id=?`, server.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.SSHTarget(ctx, server.ID); err == nil {
		t.Fatal("ignored corrupt passphrase")
	}
}

func TestServersRejectInvalidKeysBeforeSaving(t *testing.T) {
	database := testkit.Database(t)
	servers := NewServers(repo.NewServers(database), repo.NewActivity(database), strings.Repeat("key", 16))
	key, publicKey := testkit.PrivateKey(t, "ed25519", "protected-passphrase")
	for _, tc := range []struct{ name, key, passphrase, message string }{
		{"malformed", "invalid-private-material", "", "could not be parsed"},
		{"public", string(ssh.MarshalAuthorizedKey(publicKey)), "", "could not be parsed"},
		{"missing passphrase", key, "", "requires a passphrase"},
		{"wrong passphrase", key, "wrong-private-passphrase", "could not be unlocked"},
		{"oversized", strings.Repeat("x", 64*1024+1), "", "too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := servers.Create(context.Background(), CreateServerInput{Name: "Remote", Host: "host", Username: "test", AuthType: "privateKey", Secret: tc.key, Passphrase: tc.passphrase}, nil)
			var he *security.HTTPError
			if !errors.As(err, &he) || he.Status != 400 || !strings.Contains(he.Message, tc.message) || strings.Contains(he.Message, "private-material") || strings.Contains(he.Message, "private-passphrase") {
				t.Fatalf("incorrect validation error: %v", err)
			}
		})
	}
	for _, table := range []string{"servers", "activity_logs"} {
		var count int
		if err := database.QueryRow(`SELECT count(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatal("invalid key persisted or logged as success", table)
		}
	}
}

func TestExistingServerCredentialsWithoutPassphrases(t *testing.T) {
	database := testkit.Database(t)
	ctx := context.Background()
	encryptionKey := strings.Repeat("key", 16)
	servers := NewServers(repo.NewServers(database), repo.NewActivity(database), encryptionKey)
	plainKey, _ := testkit.PrivateKey(t, "rsa", "")
	for _, tc := range []struct{ authType, secret string }{{"password", "old-password"}, {"privateKey", plainKey}} {
		cipher, err := security.EncryptSecret(tc.secret, encryptionKey)
		if err != nil {
			t.Fatal(err)
		}
		// Old records omit the newly added column entirely.
		if _, err := database.Exec(`INSERT INTO servers(id,name,host,username,auth_type,secret_cipher) VALUES(?,?, 'host','dokku',?,?)`, tc.authType, tc.authType, tc.authType, cipher); err != nil {
			t.Fatal(err)
		}
		target, err := servers.SSHTarget(ctx, tc.authType)
		if err != nil || target.Passphrase != "" || (target.Password != tc.secret && target.PrivateKey != tc.secret) {
			t.Fatal("legacy credentials failed to load")
		}
	}
	server, err := servers.Create(ctx, CreateServerInput{Name: "Password", Host: "host", Username: "test", AuthType: "password", Secret: "new-password", Passphrase: "ignored"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cipher sql.NullString
	if err := database.QueryRow(`SELECT passphrase_cipher FROM servers WHERE id=?`, server.ID).Scan(&cipher); err != nil || cipher.Valid {
		t.Fatal("password authentication persisted an unused passphrase")
	}
}
