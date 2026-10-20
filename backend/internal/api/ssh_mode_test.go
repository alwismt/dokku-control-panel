package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestSSHModeStatusMetricsDockerAndActiveLogStream(t *testing.T) {
	t.Setenv("NODE_ENV", "test")
	database := testkit.Database(t)
	_, err := database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('admin','Admin','admin@example.test','admin');
INSERT INTO session(id,token,user_id,expires_at,updated_at) VALUES('s','mode-test-session','admin',?,1)`, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	var forbidden, logs atomic.Int32
	newEndpoint := func(restricted bool) int {
		return testkit.RawSSHServer(t, func(command string, ch ssh.Channel) {
			if command == sshtransport.ShellProbeCommand {
				if restricted {
					testkit.SSHExit(ch, 1)
					return
				}
				io.WriteString(ch, "dokku-control-panel-shell-probe")
			} else if command == "version" && restricted || command == "/usr/bin/dokku version" && !restricted {
				io.WriteString(ch, "dokku version 0.38.31\n")
			} else if command == "plugin:list" && restricted || command == "/usr/bin/dokku plugin:list" && !restricted {
				io.WriteString(ch, "redis 1.0.0 enabled Redis\n")
			} else if strings.HasPrefix(command, "logs ") && restricted || strings.HasPrefix(command, "/usr/bin/dokku logs ") && !restricted {
				logs.Add(1)
				io.WriteString(ch, "active remote log\n")
			} else if !restricted && strings.HasPrefix(command, "/bin/sh -c ") {
				io.WriteString(ch, "@@OS@@\nLinux\n@@HOST@@\nshell.example\n@@MEM@@\nMemTotal: 1000 kB\nMemAvailable: 400 kB\n@@NPROC@@\n4\n")
			} else if !restricted && strings.HasPrefix(command, "/usr/bin/docker ps ") {
				// An accessible daemon with no containers.
			} else {
				forbidden.Add(1)
				t.Errorf("unexpected remote command %q (restricted=%v)", command, restricted)
				testkit.SSHExit(ch, 1)
				return
			}
			testkit.SSHExit(ch, 0)
		})
	}
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("encryption", 4), Origin: "https://panel.test"})
	defer s.Executor.Close()
	handler := s.Routes()
	call := func(path, serverID string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://panel.test"+path, nil)
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "mode-test-session"})
		r.AddCookie(&http.Cookie{Name: httpx.ActiveServerCookie, Value: serverID})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, restricted := range []bool{true, false} {
		mode := "shell"
		if restricted {
			mode = "dokku"
		}
		t.Run(mode, func(t *testing.T) {
			server, err := s.Servers.Create(context.Background(), service.CreateServerInput{Name: mode, Host: "127.0.0.1", Port: newEndpoint(restricted), Username: "test", AuthType: "password", Secret: "test"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			w := call("/api/server/status", server.ID)
			var status struct {
				Connected      bool            `json:"connected"`
				SSHCommandMode string          `json:"sshCommandMode"`
				Capabilities   map[string]bool `json:"capabilities"`
				SSHResponseMs  *int64          `json:"sshResponseMs"`
				SSHCheckedAt   string          `json:"sshCheckedAt"`
				SSHSessions    map[string]any  `json:"sshSessions"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || !status.Connected || status.SSHCommandMode != mode || status.Capabilities["hostShell"] == restricted {
				t.Fatalf("incorrect connection status %d %s %v", w.Code, w.Body.String(), err)
			}
			if status.SSHResponseMs == nil || *status.SSHResponseMs < 0 || status.SSHCheckedAt == "" || status.SSHSessions["limit"] != float64(10) {
				t.Fatalf("missing SSH diagnostics: %s", w.Body.String())
			}
			w = call("/api/system/metrics", server.ID)
			var metrics httpx.Settled[service.SystemMetrics]
			if err := json.Unmarshal(w.Body.Bytes(), &metrics); err != nil {
				t.Fatal(err)
			}
			if restricted {
				if metrics.OK || metrics.Code != "SSH_SHELL_REQUIRED" || metrics.Disconnected {
					t.Fatalf("unsupported metrics reported disconnected: %s", w.Body.String())
				}
				w = call("/api/containers/logs/abc123", server.ID)
				if w.Code != 422 || !strings.Contains(w.Body.String(), "SSH_SHELL_REQUIRED") {
					t.Fatalf("incorrect direct API error: %d %s", w.Code, w.Body.String())
				}
			} else if !metrics.OK || metrics.Data.Host != "shell.example" {
				t.Fatalf("shell metrics failed: %s", w.Body.String())
			}
			w = call("/api/docker", server.ID)
			var docker struct{ DockerAvailable bool }
			if err := json.Unmarshal(w.Body.Bytes(), &docker); err != nil || docker.DockerAvailable == restricted {
				t.Fatalf("incorrect Docker availability %s", w.Body.String())
			}
			w = call("/api/apps/example/logs", server.ID)
			if !strings.Contains(w.Body.String(), "active remote log") || !strings.Contains(w.Body.String(), "event: end") {
				t.Fatalf("logs did not use selected SSH server: %s", w.Body.String())
			}
		})
	}
	if forbidden.Load() != 0 || logs.Load() != 2 {
		t.Fatal("host commands leaked or logs used the wrong target", forbidden.Load(), logs.Load())
	}
}
