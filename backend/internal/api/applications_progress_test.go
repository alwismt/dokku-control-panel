package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
)

func TestAppsProgressStreamStagesAndResult(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','apps-progress-session','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("s", 32)})
	defer s.Executor.Close()
	r := httptest.NewRequest(http.MethodGet, "/api/apps/progress", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "apps-progress-session"})
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/event-stream; charset=utf-8" {
		t.Fatalf("unexpected response: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	connecting := strings.Index(body, `"id":"connecting"`)
	appList := strings.Index(body, `"id":"app-list"`)
	reports := strings.Index(body, `"id":"reports"`)
	result := strings.Index(body, "event: result")
	if connecting < 0 || appList <= connecting || reports <= appList || result <= reports {
		t.Fatalf("progress events out of order or result missing: %s", body)
	}
	if !strings.Contains(body[result:], `"apps":[`) || !strings.Contains(body[result:], `"jobs":[`) {
		t.Fatalf("result event does not contain apps/jobs: %s", body[result:])
	}
}
