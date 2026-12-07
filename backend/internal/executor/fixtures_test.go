package executor

import (
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
)

func TestRecreatedFixtureAppDoesNotInheritTLS(t *testing.T) {
	fixture := NewFixtureExecutor()
	for _, op := range []string{"apps.destroy", "apps.create"} {
		done := make(chan StreamEnd, 1)
		h := fixture.Stream(op, map[string]any{"app": "web-frontend"}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(end StreamEnd) { done <- end }})
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("fixture operation did not finish")
		}
		h.Close()
	}
	blocks := dokku.ParseReport(fixture.Run("certs.report", map[string]any{"app": "web-frontend"}).Stdout)
	if blocks["web-frontend"]["ssl enabled"] != "false" {
		t.Fatal("recreated app inherited a certificate")
	}
}

func TestCertificateFixtureHonorsAppScope(t *testing.T) {
	fixture := NewFixtureExecutor()
	for _, tc := range []struct {
		app   string
		count int
	}{{"", 3}, {"web-frontend", 1}, {"missing", 0}} {
		args := map[string]any{}
		if tc.app != "" {
			args["app"] = tc.app
		}
		result := fixture.Run("certs.report", args)
		blocks := dokku.ParseReport(result.Stdout)
		if !result.Ok || len(blocks) != tc.count {
			t.Fatalf("%q: %#v", tc.app, result)
		}
		if tc.count == 1 {
			if _, ok := blocks[tc.app]; !ok {
				t.Fatalf("wrong app: %v", blocks)
			}
		}
	}
}

func TestFixtureDomainMutationsRejectMissingApplication(t *testing.T) {
	fixture := NewFixtureExecutor()
	for _, op := range []string{"domains.add", "domains.remove"} {
		result := fixture.Run(op, map[string]any{"app": "missing-app", "domains": []string{"example.test"}})
		if result.Ok || !strings.Contains(result.Stderr, "does not exist") {
			t.Errorf("%s result = %#v, want missing-app failure", op, result)
		}
	}
}
