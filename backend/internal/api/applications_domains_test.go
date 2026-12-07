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
)

func TestApplicationDomainEndpointsAcceptSingularAndPluralPayloads(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','domains-session','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("s", 32)})
	defer s.Executor.Close()
	handler := s.Routes()
	call := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "domains-session"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	for _, tc := range []struct {
		name string
		body any
	}{
		{name: "singular", body: map[string]string{"domain": " ONE.Example.test "}},
		{name: "plural", body: map[string][]string{"domains": {"two.example.test", "*.three.example.test"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := call(http.MethodPost, "/api/apps/fresh-app/domains/add", tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("add returned %d: %s", w.Code, w.Body.String())
			}
		})
	}

	get := call(http.MethodGet, "/api/apps/fresh-app", nil)
	if get.Code != http.StatusOK {
		t.Fatalf("get app returned %d: %s", get.Code, get.Body.String())
	}
	var response struct {
		App struct {
			Domains []string `json:"domains"`
		} `json:"app"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	want := []string{"one.example.test", "two.example.test", "*.three.example.test"}
	if len(response.App.Domains) != len(want) {
		t.Fatalf("domains = %#v, want %#v", response.App.Domains, want)
	}
	for i := range want {
		if response.App.Domains[i] != want[i] {
			t.Fatalf("domains = %#v, want %#v", response.App.Domains, want)
		}
	}

	for _, body := range []any{
		map[string]string{"domain": "one.example.test"},
		map[string][]string{"domains": {"two.example.test", "*.three.example.test"}},
	} {
		w := call(http.MethodPost, "/api/apps/fresh-app/domains/remove", body)
		if w.Code != http.StatusOK {
			t.Fatalf("remove returned %d: %s", w.Code, w.Body.String())
		}
	}
	get = call(http.MethodGet, "/api/apps/fresh-app", nil)
	if err := json.Unmarshal(get.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.App.Domains) != 0 {
		t.Fatalf("domains after remove = %#v, want empty", response.App.Domains)
	}
}

func TestApplicationDomainEndpointsRejectInvalidAndEmptyDomains(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','domains-invalid-session','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("s", 32)})
	defer s.Executor.Close()
	handler := s.Routes()
	for _, tc := range []struct {
		name string
		body string
		path string
		code int
	}{
		{name: "empty list", path: "/api/apps/fresh-app/domains/add", body: `{"domains":[]}`, code: http.StatusBadRequest},
		{name: "invalid hostname", path: "/api/apps/fresh-app/domains/add", body: `{"domains":["https://example.test"]}`, code: http.StatusBadRequest},
		{name: "plural field has wrong JSON type", path: "/api/apps/fresh-app/domains/add", body: `{"domains":"example.test"}`, code: http.StatusBadRequest},
		{name: "invalid app name", path: "/api/apps/bad_name/domains/add", body: `{"domain":"example.test"}`, code: http.StatusBadRequest},
		{name: "Dokku reports missing app", path: "/api/apps/missing-app/domains/add", body: `{"domain":"example.test"}`, code: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "domains-invalid-session"})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("expected status %d, got %d: %s", tc.code, w.Code, w.Body.String())
			}
		})
	}
}
