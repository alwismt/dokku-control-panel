package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
)

func TestSelectedServerStatusAndUnavailableData(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','test-session','admin',?,1); INSERT INTO servers(id,name,host,username,auth_type,secret_cipher) VALUES('remote','Remote','remote.example','root','privateKey','unused')`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, ExecutorSocket: "/missing-local.sock", BetterAuthSecret: strings.Repeat("s", 32)})
	resolved := 0
	s.Executor.ResolveTarget = func(_ context.Context, id string) (executor.SSHTarget, error) {
		resolved++
		if id != "remote" {
			t.Errorf("wrong target %s", id)
		}
		return executor.SSHTarget{}, fmt.Errorf("SSH credentials unavailable")
	}
	defer s.Executor.Close()
	handler := s.Routes()
	get := func(path, server string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "test-session"})
		r.AddCookie(&http.Cookie{Name: httpx.ActiveServerCookie, Value: server})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 {
			t.Fatalf("%s: %d %#v", path, w.Code, body)
		}
		return body
	}
	layout := get("/api/layout", "remote")
	if resolved != 0 {
		t.Fatal("bootstrap issued an SSH command")
	}
	if _, ok := layout["server"]; ok {
		t.Fatal("bootstrap must not include remote status")
	}
	status := get("/api/server/status", "remote")
	if status["connected"] != false || status["fixtures"] != false || !strings.Contains(status["error"].(string), "SSH") {
		t.Fatal(status)
	}
	if status["sshResponseMs"] == nil || status["sshCheckedAt"] == nil || status["sshSessions"].(map[string]any)["limit"] != float64(10) {
		t.Fatalf("SSH diagnostics missing on failed probe: %#v", status)
	}
	before := resolved
	servers := get("/api/servers", "remote")
	if resolved != before {
		t.Fatal("server registry issued an SSH command")
	}
	metrics := get("/api/system/metrics", "remote")
	if metrics["ok"] != false {
		t.Fatal("metrics masked the SSH failure")
	}
	if servers["executorMode"] != "ssh" || servers["activeServerId"] != "remote" {
		t.Fatal(servers)
	}
	dashboard := get("/api/dashboard", "remote")
	for _, key := range []string{"apps", "services", "metrics"} {
		if dashboard[key].(map[string]any)["ok"] != false {
			t.Fatalf("%s masked failure: %#v", key, dashboard[key])
		}
	}
	local := get("/api/server/status", "local")
	if local["connected"] != true || local["fixtures"] != true {
		t.Fatal(local)
	}
}
