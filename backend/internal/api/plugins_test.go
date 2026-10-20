package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestPluginInstallAdminBoundaryJobAndRestrictedSSH(t *testing.T) {
	t.Setenv("NODE_ENV", "test")
	database := testkit.Database(t)
	_, err := database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@test','admin'),('viewer','Viewer','viewer@test','viewer');
INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('a','plugin-admin','admin',?,1),('v','plugin-viewer','viewer',?,1)`, time.Now().Add(time.Hour).UnixMilli(), time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("secret", 8), Origin: "https://panel.test"})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.Jobs.Shutdown(ctx)
		s.Executor.Close()
	})
	handler := s.Routes()
	call := func(method, path, token, origin, serverID string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://panel.test"+path, bytes.NewBufferString(`{"url":"https://untrusted.invalid/plugin.git","plugin":"untrusted"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		if serverID != "" {
			r.AddCookie(&http.Cookie{Name: httpx.ActiveServerCookie, Value: serverID})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ token, origin string }{{"", "https://panel.test"}, {"plugin-viewer", "https://panel.test"}, {"plugin-admin", "https://foreign.test"}} {
		w := call("POST", "/api/plugins/letsencrypt/install", tc.token, tc.origin, "local")
		if w.Code != 401 && w.Code != 403 {
			t.Fatalf("unprotected setup: %d %s", w.Code, w.Body.String())
		}
	}
	w := call("POST", "/api/plugins/letsencrypt/install", "plugin-admin", "https://panel.test", "local")
	var response struct{ JobID string }
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 200 || response.JobID == "" {
		t.Fatalf("setup did not return a job: %d %s", w.Code, w.Body.String())
	}
	var job *model.OperationJob
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		job, err = s.Jobs.Get(context.Background(), response.JobID)
		if err != nil {
			t.Fatal(err)
		}
		if !job.Live {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job == nil || job.Status != "success" || job.Kind != "plugin.install" || job.Plugin == nil || *job.Plugin != "letsencrypt" || job.ServerID != "local" || strings.Contains(job.Logs, "untrusted") {
		t.Fatalf("unsafe or failed job: %#v", job)
	}
	// Installing the plugin/renewal job must never issue a certificate.
	app, err := s.Apps.Get(context.Background(), "fresh-app", nil)
	if err != nil || app.SSLEnabled == nil || *app.SSLEnabled {
		t.Fatal("plugin setup enabled TLS")
	}
	port := testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
		if command == sshtransport.ShellProbeCommand {
			testkit.SSHExit(ch, 1)
			return
		}
		if command != "version" {
			t.Errorf("unexpected restricted command %q", command)
		}
		io.WriteString(ch, "dokku version 0.38.31\n")
		testkit.SSHExit(ch, 0)
	})
	server, err := s.Servers.Create(context.Background(), service.CreateServerInput{Name: "Restricted", Host: "127.0.0.1", Port: port, Username: "dokku", AuthType: "password", Secret: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w = call("POST", "/api/plugins/letsencrypt/install", "plugin-admin", "https://panel.test", server.ID)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "SSH_SHELL_REQUIRED") {
		t.Fatalf("restricted setup allowed: %d %s", w.Code, w.Body.String())
	}
	w = call("GET", "/api/operations/jobs/"+response.JobID, "plugin-admin", "https://panel.test", server.ID)
	if w.Code != 404 {
		t.Fatal("job leaked to another selected server")
	}
}
