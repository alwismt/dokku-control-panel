package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

func TestServiceOverviewReportFormats(t *testing.T) {
	for _, plugin := range servicePlugins {
		for _, hyphenated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/hyphenated=%v", plugin, hyphenated), func(t *testing.T) {
				root := "/var/lib/dokku/services/" + plugin + "/cache"
				report := fmt.Sprintf(`=====> %s cache information
       Status: running
       Version: %s:7.4
       Image: registry.example.test:5000/custom/%s
       Image version: 7.4
       Internal ip: 172.18.0.2
       Exposed ports: -
       Config dir: %s/config
       Data dir: %s/data
       Service root: %s
       Id: abc123def456
       Backend: docker
       Definition: %s-7
       Memory: 256m
       Shm size: 64m
       Restart policy: unless-stopped
       Log driver: json-file
       Initial network: bridge
       Post create network: private
       Post start network: shared
       Links: web api
`, plugin, plugin, plugin, root, root, root, plugin)
				if hyphenated {
					for _, key := range serviceDetailKeys {
						report = strings.ReplaceAll(report, strings.ToUpper(key[:1])+key[1:]+":", strings.ReplaceAll(key, " ", "-")+":")
					}
				}
				info := parseServiceInfo(plugin, "cache", report)
				if info.Status == nil || *info.Status != "running" || info.Version == nil || *info.Version != plugin+":7.4" {
					t.Fatalf("missing status/version: %#v", info)
				}
				for key, want := range map[string]string{"config dir": root + "/config", "data dir": root + "/data", "service root": root, "internal ip": "172.18.0.2", "exposed ports": "-", "post create network": "private", "post start network": "shared", "id": "abc123def456"} {
					if info.Details[key] != want {
						t.Errorf("%s=%q want %q", key, info.Details[key], want)
					}
				}
				if len(info.Details) != len(serviceDetailKeys) || len(info.Links) != 2 {
					t.Fatalf("incomplete report: %#v", info)
				}
			})
		}
	}
}

func TestServiceOverviewOmissionAndRedaction(t *testing.T) {
	info := parseServiceInfo("redis", "cache", `Status: stopped
Exposed-ports:
Config-dir: /srv/redis/config
Image: registry://admin:embedded-secret@registry/image
Dsn: redis://u:dsn-secret@localhost
Exposed dsn: redis://u:exposed-secret@localhost
Password: password-secret
Custom-env: CUSTOM_VALUE=environment-secret
Config-options: --requirepass option-secret
Backup-access-key-id: backup-secret
Unknown-field: unknown-secret
`)
	if value, present := info.Details["exposed ports"]; !present || value != "" {
		t.Fatal("lost explicitly empty ports")
	}
	if _, present := info.Details["internal ip"]; present {
		t.Fatal("invented missing IP")
	}
	if info.Version != nil || info.Links == nil {
		t.Fatal("unexpected defaults")
	}
	if len(info.Details) != 4 {
		t.Fatalf("unapproved report fields: %#v", info.Details)
	}
	for _, value := range info.Details {
		if strings.Contains(value, "secret") {
			t.Fatalf("leaked secret: %s", value)
		}
	}
	if !strings.Contains(info.Details["image"], "********") {
		t.Fatal("image credentials not redacted")
	}
}

func TestServiceOverviewFixtures(t *testing.T) {
	exec := executor.New(config.Config{UseFixtures: true})
	defer exec.Close()
	info, err := NewDatastores(exec).Get(context.Background(), "redis", "cache", nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.Details["version"] != "redis:7" || info.Details["service root"] != "/var/lib/dokku/services/redis/cache" || info.Details["backend"] != "docker" {
		t.Fatalf("missing fixture overview: %#v", info.Details)
	}
}
