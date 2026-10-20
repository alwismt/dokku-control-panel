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

func TestDiscoveryDistinguishesDockerAndExecutorFailures(t *testing.T) {
	for _, tc := range []struct{ failure, want string }{
		{"Docker CLI was not found on this machine", "Docker CLI was not found"},
		{"Cannot connect to the Docker daemon at unix:///local/socket. Is the docker daemon running?", "Docker daemon is unavailable for the selected context"},
		{"permission denied while trying to connect to the Docker daemon socket", "Docker access was denied"},
		{"Cannot connect to the configured panel executor: permission denied", "Cannot connect to the configured panel executor"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			client := New(func(context.Context, string, map[string]any, dokku.RequestMeta) (dokku.ExecResult, error) {
				return dokku.ExecResult{Stderr: tc.failure}, nil
			})
			result := client.Discover(context.Background(), dokku.RequestMeta{})
			if result.Available || !strings.HasPrefix(fmt.Sprint(result.Error), tc.want) {
				t.Fatalf("%#v", result)
			}
		})
	}
}
