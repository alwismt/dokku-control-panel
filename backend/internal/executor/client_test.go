package executor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
)

func TestInvalidExecutorArgumentsAreValidationErrors(t *testing.T) {
	e := New(config.Config{UseFixtures: true})
	defer e.Close()
	_, err := e.Execute(context.Background(), "domains.add", map[string]any{
		"app": "fresh-app", "domains": []string{"https://bad.example.test"},
	}, RequestMeta{ServerID: "local"})
	var de *dokku.Error
	if !errors.As(err, &de) || de.Code != "VALIDATION" || dokku.HTTPStatus(de) != 400 {
		t.Fatalf("invalid argument error = %#v, want HTTP 400 validation error", err)
	}

	_, err = e.OpenStream("docker.logs.follow", map[string]any{"container": "../invalid"}, StreamHandlers{}, RequestMeta{ServerID: "local"})
	if !errors.As(err, &de) || de.Code != "VALIDATION" || dokku.HTTPStatus(de) != 400 {
		t.Fatalf("invalid stream argument error = %#v, want HTTP 400 validation error", err)
	}
}

func TestLocalDockerUsesPATHAndConnectionSettings(t *testing.T) {
	for _, location := range []string{"usr/bin", "usr/local/bin", "opt/homebrew/bin", ".docker/bin"} {
		t.Run(location, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), location)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "docker")
			script := `#!/bin/sh
printf '%s\n' "$1" "$HOME" "$DOCKER_HOST" "$DOCKER_CONTEXT" "$DOCKER_CONFIG" "$DOCKER_TLS" "$DOCKER_TLS_VERIFY" "$DOCKER_CERT_PATH" "$DOCKER_API_VERSION" "${BETTER_AUTH_SECRET:-clean}" "${UNRELATED_SETTING:-clean}"
`
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			t.Setenv("HOME", "/test-home")
			t.Setenv("DOCKER_HOST", "unix:///test-home/.colima/default/docker.sock")
			t.Setenv("DOCKER_CONTEXT", "desktop-linux")
			t.Setenv("DOCKER_CONFIG", "/test-docker-config")
			t.Setenv("DOCKER_TLS", "1")
			t.Setenv("DOCKER_TLS_VERIFY", "1")
			t.Setenv("DOCKER_CERT_PATH", "/test-certs")
			t.Setenv("DOCKER_API_VERSION", "1.45")
			t.Setenv("BETTER_AUTH_SECRET", "do-not-inherit")
			t.Setenv("UNRELATED_SETTING", "do-not-inherit")
			e := New(config.Config{DokkuBin: "/missing/dokku"})
			defer e.Close()
			if e.Mode("local") != "local" || e.runner.DockerBin != binary {
				t.Fatalf("wrong local Docker selection: %s %s", e.Mode("local"), e.runner.DockerBin)
			}
			wantEnv := "/test-home\nunix:///test-home/.colima/default/docker.sock\ndesktop-linux\n/test-docker-config\n1\n1\n/test-certs\n1.45\nclean\nclean\n"
			result, err := e.Execute(context.Background(), "docker.ps", nil, RequestMeta{ServerID: "local"})
			if err != nil || !result.Ok || result.Stdout != "ps\n"+wantEnv {
				t.Fatalf("local Docker result: %#v, %v", result, err)
			}

			var output strings.Builder
			ended := make(chan StreamEnd, 1)
			handle, err := e.OpenStream("docker.logs.follow", map[string]any{"container": "abc123"}, StreamHandlers{
				OnData: func(c StreamChunk) { output.WriteString(c.Data) },
				OnEnd:  func(end StreamEnd) { ended <- end },
			}, RequestMeta{ServerID: "local"})
			if err != nil {
				t.Fatal(err)
			}
			defer handle.Close()
			select {
			case end := <-ended:
				if end.Reason != "exit" || end.ExitCode == nil || *end.ExitCode != 0 || output.String() != "logs\n"+wantEnv {
					t.Fatalf("local Docker stream: %#v, %q", end, output.String())
				}
			case <-time.After(3 * time.Second):
				t.Fatal("local Docker stream did not complete")
			}
		})
	}
}

func TestMissingExecutorSocketDoesNotFallBackToLocal(t *testing.T) {
	e := New(config.Config{ExecutorSocket: filepath.Join(t.TempDir(), "missing.sock")})
	defer e.Close()
	if e.Mode("local") != "socket" {
		t.Fatal("explicit socket configuration must be honored")
	}
	_, err := e.Execute(context.Background(), "docker.ps", nil, RequestMeta{ServerID: "local"})
	if err == nil || !strings.Contains(err.Error(), "configured panel executor") {
		t.Fatalf("expected actionable executor error, got %v", err)
	}
	ended := make(chan StreamEnd, 1)
	handle, err := e.OpenStream("docker.logs.follow", map[string]any{"container": "abc123"}, StreamHandlers{
		OnData: func(StreamChunk) { t.Error("unexpected local Docker output") },
		OnEnd:  func(end StreamEnd) { ended <- end },
	}, RequestMeta{ServerID: "local"})
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	select {
	case end := <-ended:
		if end.Reason != "error" || !strings.Contains(end.Error, "configured panel executor") {
			t.Fatalf("expected actionable executor stream error, got %#v", end)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("socket stream did not complete")
	}
}
