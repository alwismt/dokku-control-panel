package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{DatabaseURL: filepath.Join(t.TempDir(), "panel.db"), SetupTokenFile: filepath.Join(t.TempDir(), "setup.token"), UseFixtures: true, BetterAuthSecret: strings.Repeat("s", 32)}
}

func TestApplicationLifecycle(t *testing.T) {
	a, err := New(context.Background(), testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a.Close(ctx)
	a.Close(ctx)
	if err := a.Database.Ping(); err == nil {
		t.Fatal("database still open")
	}
	if _, err := a.API.Jobs.Start(context.Background(), "app.create", "", "demo", "/apps", nil); err == nil {
		t.Fatal("accepted work after shutdown")
	}
	w = httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
	if w.Code != 503 {
		t.Fatal("accepted request after close")
	}
}

func TestPartialStartupCleansDatabase(t *testing.T) {
	cfg := testConfig(t)
	cfg.SetupTokenFile = filepath.Join(cfg.DatabaseURL, "impossible", "token")
	if a, err := New(context.Background(), cfg); err == nil || a != nil {
		t.Fatal("expected setup initialization failure")
	}
	cfg.SetupTokenFile = filepath.Join(t.TempDir(), "token")
	a, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.Close(context.Background())
}

func TestShutdownCancelsHTTPStreamsBeforeClosingDatabase(t *testing.T) {
	cfg := testConfig(t)
	a, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	// A request already in flight must see cancellation while the database is open.
	started := make(chan struct{})
	finished := make(chan struct{}, 1)
	writeErrors := make(chan error, 1)
	h := a.Handler()
	// Use a real fixture log endpoint to exercise middleware and stream cleanup.
	_, err = a.Database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@test','admin'); INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','token','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		h.ServeHTTP(checkingWriter{ResponseWriter: w, check: func() {
			if err := a.Database.Ping(); err != nil {
				select {
				case writeErrors <- err:
				default:
				}
			}
		}}, r)
		finished <- struct{}{}
	}))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/apps/web-frontend/logs", nil)
	req.AddCookie(&http.Cookie{Name: "dokku-panel.session_token", Value: "token"})
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_ = a.Shutdown(ctx, srv.Config)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("stream handler did not exit")
	}
	select {
	case err := <-writeErrors:
		t.Fatal("database closed before stream callbacks exited", err)
	default:
	}
	if err := a.Database.Ping(); err == nil {
		t.Fatal("database still open")
	}
}

type checkingWriter struct {
	http.ResponseWriter
	check func()
}

func (w checkingWriter) Write(p []byte) (int, error) { w.check(); return w.ResponseWriter.Write(p) }
func (w checkingWriter) Flush()                      { w.check(); w.ResponseWriter.(http.Flusher).Flush() }
