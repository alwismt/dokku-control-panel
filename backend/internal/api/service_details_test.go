package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

func TestServiceDetailAPIIncludesOnlyOperationalMetadata(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "dokku")
	report := `=====> redis cache information
       Status: running
       Version: redis:7.4
       Internal-ip: 172.18.0.2
       Exposed-ports:
       Config-dir: /srv/cache/config
       Data-dir: /srv/cache/data
       Service-root: /srv/cache
       Id: abc123
       Backend: docker
       Links: web
       Dsn: redis://user:dsn-secret@localhost
       Custom-env: VALUE=env-secret
       Config-options: --password=config-secret
       Password: private-secret
`
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat <<'REPORT'\n"+report+"REPORT\n"), 0700); err != nil {
		t.Fatal(err)
	}
	exec := executor.New(config.Config{DokkuBin: bin})
	defer exec.Close()
	s := &Server{Dependencies: Dependencies{Stores: service.NewDatastores(exec)}}
	request := httptest.NewRequest("GET", "/api/services/redis/cache", nil)
	request.SetPathValue("type", "redis")
	request.SetPathValue("name", "cache")
	response := httptest.NewRecorder()
	s.getService(response, request, &model.Session{User: model.User{Email: "admin@test"}})
	if response.Code != 200 {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	var body struct {
		Service model.ServiceInfo `json:"service"`
		IsHost  bool              `json:"isHost"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.IsHost || body.Service.Details["internal ip"] != "172.18.0.2" || body.Service.Details["service root"] != "/srv/cache" || len(body.Service.Links) != 1 {
		t.Fatalf("bad response: %s", response.Body.String())
	}
	if ports, present := body.Service.Details["exposed ports"]; !present || ports != "" {
		t.Fatal("missing explicit unexposed value")
	}
	if strings.Contains(response.Body.String(), "secret") || strings.Contains(response.Body.String(), "config-options") || strings.Contains(response.Body.String(), "custom-env") {
		t.Fatalf("unsafe response: %s", response.Body.String())
	}
}
