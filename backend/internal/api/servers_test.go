package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestServerAPIPrivateKeyAliasesAndPassphraseBoundary(t *testing.T) {
	t.Setenv("NODE_ENV", "test")
	database := testkit.Database(t)
	_, err := database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin');
INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','server-test-session','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("encryption", 4), Origin: "https://panel.test"})
	defer s.Executor.Close()
	handler := s.Routes()
	call := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "https://panel.test"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://panel.test")
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "server-test-session"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	passphrase := "  secret-passphrase-marker\t "
	key, _ := testkit.PrivateKey(t, "ed25519", passphrase)
	for _, field := range []string{"secret", "privateKey"} {
		body := map[string]any{"name": "Remote", "host": "host", "username": "dokku", "authType": "privateKey", field: key, "passphrase": passphrase}
		w := call("POST", "/api/servers", body)
		if w.Code != 200 {
			t.Fatalf("%s alias failed: %d %s", field, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "PRIVATE KEY") || strings.Contains(w.Body.String(), "passphrase") {
			t.Fatal("creation response leaked credentials")
		}
		var created struct {
			Server struct{ ID string }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		target, err := s.Servers.SSHTarget(context.Background(), created.Server.ID)
		if err != nil || target.PrivateKey != key || target.Passphrase != passphrase {
			t.Fatal("API did not preserve credentials")
		}
		for _, supplied := range []string{"", "wrong-passphrase-marker"} {
			body["passphrase"] = supplied
			w = call("POST", "/api/servers", body)
			if w.Code != 400 || strings.Contains(w.Body.String(), "PRIVATE KEY") || strings.Contains(w.Body.String(), "passphrase-marker") {
				t.Fatalf("unsafe or incorrect validation response: %d %s", w.Code, w.Body.String())
			}
		}
	}
	for _, path := range []string{"/api/servers", "/api/layout", "/api/activity"} {
		w := call("GET", path, nil)
		if w.Code != 200 || strings.Contains(w.Body.String(), "PRIVATE KEY") || strings.Contains(w.Body.String(), "passphrase") || strings.Contains(w.Body.String(), "cipher") {
			t.Fatalf("unsafe public response: %s %d %s", path, w.Code, w.Body.String())
		}
	}
}
