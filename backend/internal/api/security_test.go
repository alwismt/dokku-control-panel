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
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

func TestBrowserSecretBoundaryAndAuditedReveal(t *testing.T) {
	t.Setenv("NODE_ENV", "test")
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin'),('viewer','Viewer','viewer@example.test','viewer'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','test-admin-session','admin',?,1),('v','test-viewer-session','viewer',?,1)`, time.Now().Add(time.Hour).UnixMilli(), time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("backend-secret", 4)
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: key, Origin: "https://panel.test"})
	defer s.Executor.Close()
	handler := s.Routes()
	call := func(method, path, token, origin string, body any) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "https://panel.test"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, token := range []string{"", "test-viewer-session"} {
		for _, path := range []string{"/api/servers", "/api/apps/web-frontend/env", "/api/activity", "/api/operations/jobs/missing"} {
			if w := call("GET", path, token, "", nil); w.Code != 401 && w.Code != 403 {
				t.Fatalf("unprotected %s: %d", path, w.Code)
			}
		}
		if w := call("POST", "/api/apps/web-frontend/env/reveal", token, "https://panel.test", map[string]string{"name": "DATABASE_URL"}); w.Code != 401 && w.Code != 403 {
			t.Fatal("unprotected reveal")
		}
	}
	credential := "private-ssh-credential"
	w := call("POST", "/api/servers", "test-admin-session", "https://panel.test", map[string]any{"name": "Remote", "host": "remote.test", "username": "dokku", "authType": "password", "secret": credential})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, path := range []string{"/api/servers", "/api/auth/session", "/api/layout", "/api/apps/web-frontend/env", "/api/activity"} {
		w := call("GET", path, "test-admin-session", "", nil)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		for _, secret := range []string{credential, key, "test-admin-session", "fixture-pass"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("%s leaked %s", path, secret)
			}
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("secret response cacheable")
		}
	}
	w = call("POST", "/api/apps/web-frontend/env/reveal", "test-admin-session", "https://evil.test", map[string]string{"name": "DATABASE_URL"})
	if w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	w = call("POST", "/api/apps/web-frontend/env/reveal", "test-admin-session", "https://panel.test", map[string]string{"name": "DATABASE_URL"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "fixture-pass") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/reveal", "test-admin-session", "https://panel.test", map[string]string{"key": "DATABASE_URL"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "fixture-pass") {
		t.Fatal("key payload could not reveal env", w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/set", "test-admin-session", "https://panel.test", map[string]string{"key": "API_TOKEN", "value": "updated", "restart": "off"})
	if w.Code != 200 {
		t.Fatal("key payload could not set env", w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/unset", "test-admin-session", "https://panel.test", map[string]string{"key": "API_TOKEN"})
	if w.Code != 200 {
		t.Fatal("key payload could not unset env", w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/bulk", "test-admin-session", "https://panel.test", map[string]string{"text": "# config\nexport NODE_ENV=production\nTOKEN=\"one=two\"", "restart": "off"})
	if w.Code != 200 {
		t.Fatal("bulk env update failed", w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/bulk", "test-admin-session", "https://panel.test", map[string]string{"text": "invalid"})
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Line 1: expected KEY=value") {
		t.Fatal("malformed bulk env did not return a useful error", w.Code, w.Body.String())
	}
	w = call("POST", "/api/apps/web-frontend/env/reveal", "test-admin-session", "https://panel.test", map[string]string{})
	if w.Code != 400 || !strings.Contains(w.Body.String(), "key is required") {
		t.Fatal("missing reveal key did not return a useful error", w.Code, w.Body.String())
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM activity_logs WHERE action='config.reveal' AND metadata LIKE '%DATABASE_URL%' AND user_id='admin'`).Scan(&count); err != nil || count != 2 {
		t.Fatal("reveal not audited", count, err)
	}
	w = call("GET", "/api/activity", "test-admin-session", "", nil)
	if strings.Contains(w.Body.String(), "fixture-pass") {
		t.Fatal("reveal leaked into activity")
	}
}
func TestErrorsNeverReturnConfigOutput(t *testing.T) {
	for _, op := range []string{"config.set", "config.show", "config.get", "config.unset"} {
		err := dokku.FailureToError(op, dokku.ExecResult{Stdout: "ANY_KEY=arbitrary-secret", Stderr: "arbitrary-secret"})
		if strings.Contains(err.Error(), "arbitrary-secret") {
			t.Fatal(err)
		}
	}
	for _, err := range []error{&dokku.Error{Code: "FAILED", Message: "PASSWORD=hidden-error-secret"}, &security.HTTPError{Status: 400, Message: "PASSWORD=hidden-error-secret"}} {
		w := httptest.NewRecorder()
		httpx.WriteError(w, nil, err)
		if strings.Contains(w.Body.String(), "hidden-error-secret") {
			t.Fatal(w.Body.String())
		}
	}
}
