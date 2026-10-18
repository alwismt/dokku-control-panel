package docker

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
)

func TestDiscoveryUsesSelectedServerAndPreservesEmptyResults(t *testing.T) {
	for _, output := range []string{"", "not-json\n{\"ID\":\"container\",\"Names\":\"demo\"}\n"} {
		client := New(func(ctx context.Context, op string, args map[string]any, meta dokku.RequestMeta) (dokku.ExecResult, error) {
			if op != "docker.ps" || meta.ServerID != "remote" || meta.Actor != "admin@example.test" {
				t.Fatalf("wrong execution context %s %#v", op, meta)
			}
			return dokku.ExecResult{Ok: true, Stdout: output}, nil
		})
		d := client.Discover(context.Background(), dokku.RequestMeta{ServerID: "remote", Actor: "admin@example.test"})
		if !d.Available || d.Containers == nil || d.Warnings == nil {
			t.Fatal(d)
		}
		if output != "" && len(d.Containers) != 1 {
			t.Fatal(d)
		}
	}
}
func TestDiscoveryFailureRedactsSecrets(t *testing.T) {
	client := New(func(context.Context, string, map[string]any, dokku.RequestMeta) (dokku.ExecResult, error) {
		return dokku.ExecResult{}, fmt.Errorf("SSH password=private-secret")
	})
	d := client.Discover(context.Background(), dokku.RequestMeta{})
	if d.Available || len(d.Warnings) != 1 || strings.Contains(d.Warnings[0], "private-secret") {
		t.Fatal(d)
	}
}
