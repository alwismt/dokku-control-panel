package service

import (
	"context"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestCertificateReportUsesExplicitEnabledAndOwnMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, value    string
		known, enabled bool
	}{
		{"disabled directory exists", "false", true, false},
		{"enabled", "true", true, true},
		{"missing status", "", false, false},
		{"invalid status", "unknown", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block := map[string]string{"ssl enabled": tc.value, "ssl dir": "/home/dokku/example/tls", "ssl hostnames": "secure.example.org", "ssl issuer": "Test CA", "ssl subject": "CN=secure.example.org", "ssl starts at": "Oct  5 00:00:00 2026 GMT", "ssl expires at": "2027-01-03T00:00:00Z", "ssl verified": "verified"}
			reports := applicationReports{certs: map[string]map[string]string{"example": block}, domains: map[string]map[string]string{"example": {"domains app vhosts": "other.example.org"}}}
			app := reports.application("example", nil)
			if !tc.known {
				if app.SSL != nil || app.SSLEnabled != nil {
					t.Fatal("unknown TLS status became a boolean")
				}
				return
			}
			if app.SSLEnabled == nil || *app.SSLEnabled != tc.enabled || app.SSL == nil || app.SSL.Enabled != tc.enabled {
				t.Fatal("incorrect TLS status")
			}
			ssl := app.SSL
			if len(ssl.Hostnames) != 1 || ssl.Hostnames[0] != "secure.example.org" || ssl.Issuer == nil || *ssl.Issuer != "Test CA" || ssl.Subject == nil || ssl.StartsAt == nil || *ssl.StartsAt != "2026-10-05T00:00:00Z" || ssl.ExpiresAt == nil || ssl.Verified == nil {
				t.Fatalf("missing certificate metadata: %#v", ssl)
			}
		})
	}
	app := (applicationReports{certs: map[string]map[string]string{"example": {"ssl enabled": "true", "ssl expires at": "invalid"}}, domains: map[string]map[string]string{"example": {"domains app vhosts": "domain.example.org"}}}).application("example", nil)
	if app.SSL == nil || len(app.SSL.Hostnames) != 0 || app.SSL.ExpiresAt != nil || app.SSL.Issuer != nil {
		t.Fatal("invented missing certificate details")
	}
}

func TestCertificateIssuanceRequiresDeploymentDomainsAndKnownState(t *testing.T) {
	database := testkit.Database(t)
	exec := executor.New(config.Config{UseFixtures: true})
	defer exec.Close()
	apps := NewApplications(repo.NewApplications(database), repo.NewActivity(database), exec)
	if err := apps.EnableSSL(context.Background(), "fresh-app", nil); err == nil {
		t.Fatal("issued certificate for undeployed app")
	}
	before, err := apps.Get(context.Background(), "fresh-app", nil)
	if err != nil || before.SSLEnabled == nil || *before.SSLEnabled {
		t.Fatal("fresh app has TLS")
	}
	if err := apps.DisableSSL(context.Background(), "web-frontend", nil); err != nil {
		t.Fatal(err)
	}
	app, err := apps.Get(context.Background(), "web-frontend", nil)
	if err != nil || app.SSLEnabled == nil || *app.SSLEnabled {
		t.Fatal("fixture TLS disable had no effect")
	}
	if err := apps.EnableSSL(context.Background(), "web-frontend", nil); err != nil {
		t.Fatal(err)
	}
	app, err = apps.Get(context.Background(), "web-frontend", nil)
	if err != nil || app.SSLEnabled == nil || !*app.SSLEnabled {
		t.Fatal("fixture TLS enable had no effect")
	}
}
