package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
)

// Every protected route must retain the same setup and unauthenticated response.
func TestProtectedRouteContracts(t *testing.T) {
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	s := newTestServer(database, config.Config{UseFixtures: true, BetterAuthSecret: strings.Repeat("s", 32)})
	t.Cleanup(s.Executor.Close)
	h := s.Routes()
	routes := []string{
		"POST /api/auth/change-password",
		"GET /api/layout",
		"GET /api/server/status",
		"GET /api/system/metrics",
		"GET /api/dashboard",
		"GET /api/activity",
		"GET /api/system/status",
		"GET /api/apps",
		"GET /api/apps/progress",
		"POST /api/apps",
		"GET /api/apps/{name}",
		"DELETE /api/apps/{name}",
		"POST /api/apps/{name}/restart",
		"POST /api/apps/{name}/start",
		"POST /api/apps/{name}/stop",
		"POST /api/apps/{name}/rebuild",
		"GET /api/apps/{name}/overview",
		"GET /api/apps/{name}/overview/progress",
		"GET /api/apps/{name}/activity",
		"GET /api/apps/{name}/env",
		"POST /api/apps/{name}/env/set",
		"POST /api/apps/{name}/env/bulk",
		"POST /api/apps/{name}/env/unset",
		"POST /api/apps/{name}/env/reveal",
		"POST /api/apps/{name}/domains/add",
		"POST /api/apps/{name}/domains/remove",
		"POST /api/apps/{name}/processes/scale",
		"POST /api/apps/{name}/processes/restart",
		"POST /api/apps/{name}/tls/enable",
		"POST /api/apps/{name}/tls/disable",
		"PUT /api/apps/{name}/metadata",
		"POST /api/apps/{name}/infrastructure/refresh",
		"GET /api/apps/{name}/logs",
		"GET /api/services",
		"GET /api/services/progress",
		"POST /api/services",
		"GET /api/services/{type}/{name}",
		"DELETE /api/services/{type}/{name}",
		"POST /api/services/{type}/{name}/link",
		"POST /api/services/{type}/{name}/unlink",
		"POST /api/services/{type}/{name}/start",
		"POST /api/services/{type}/{name}/stop",
		"POST /api/services/{type}/{name}/restart",
		"GET /api/services/{type}/{name}/logs",
		"GET /api/services/{type}/{name}/logs/stream",
		"GET /api/services/{type}/{name}/activity",
		"GET /api/servers",
		"POST /api/servers",
		"DELETE /api/servers/{id}",
		"POST /api/servers/select",
		"GET /api/docker",
		"POST /api/docker/refresh",
		"GET /api/users",
		"GET /api/operations/jobs/{id}",
		"POST /api/plugins/letsencrypt/install",
		"GET /api/containers/logs/{id}",
	}
	for _, setup := range []bool{false, true} {
		if setup {
			if _, err := database.Exec(`INSERT INTO "user"(id,name,email,role) VALUES('contract-admin','Admin','contract@example.test','admin')`); err != nil {
				t.Fatal(err)
			}
		}
		for _, route := range routes {
			method, path, _ := strings.Cut(route, " ")
			path = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(path, "{name}", "demo"), "{type}", "postgres"), "{id}", "missing"), "{", "")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			status, body := 503, `{"error":"setup_required"}`
			if setup {
				status, body = 401, `{"error":"unauthenticated"}`
			}
			if w.Code != status || strings.TrimSpace(w.Body.String()) != body {
				t.Errorf("setup=%v %s: %d %s", setup, route, w.Code, w.Body.String())
			}
		}
	}
}
