package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromEnvRejectsShortSecret(t *testing.T) {
	_, err := LoadFromEnv(func(k string) string {
		if k == "BETTER_AUTH_SECRET" {
			return "too-short"
		}
		return ""
	})
	if err == nil {
		t.Fatal("expected error for short BETTER_AUTH_SECRET")
	}
}

func TestLoadFromEnvDefaults(t *testing.T) {
	secret := "01234567890123456789012345678901"
	cfg, err := LoadFromEnv(func(k string) string {
		if k == "BETTER_AUTH_SECRET" {
			return secret
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Origin != "http://127.0.0.1:8080" {
		t.Fatalf("origin default: %q", cfg.Origin)
	}
	if cfg.Port != 8080 || cfg.Host != "127.0.0.1" {
		t.Fatalf("host/port: %s:%d", cfg.Host, cfg.Port)
	}
}

func TestLoadMissingDotEnvOK(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	t.Setenv("BETTER_AUTH_SECRET", "01234567890123456789012345678901")
	t.Setenv("ORIGIN", "http://localhost:8080")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Origin != "http://localhost:8080" {
		t.Fatalf("got origin %q", cfg.Origin)
	}
}

func TestLoadDotEnvDoesNotOverwriteExistingEnv(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	envPath := filepath.Join(dir, ".env")
	content := "BETTER_AUTH_SECRET=from-dotenv-file-must-be-32chars!!\nORIGIN=http://from-dotenv:5173\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("BETTER_AUTH_SECRET", "from-process-env-must-be-32chars!!")
	t.Setenv("ORIGIN", "http://localhost:8080")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BetterAuthSecret != "from-process-env-must-be-32chars!!" {
		t.Fatalf("env should win over .env, got %q", cfg.BetterAuthSecret)
	}
	if cfg.Origin != "http://localhost:8080" {
		t.Fatalf("ORIGIN env should win, got %q", cfg.Origin)
	}
}

func TestLoadReadsDotEnvWhenUnset(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	secret := "from-dotenv-only-value-32chars!!!"
	content := "BETTER_AUTH_SECRET=" + secret + "\nORIGIN=http://localhost:5173\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Clear so dotenv can populate (t.Setenv with empty may still "set" the key).
	os.Unsetenv("BETTER_AUTH_SECRET")
	os.Unsetenv("ORIGIN")
	t.Cleanup(func() {
		os.Unsetenv("BETTER_AUTH_SECRET")
		os.Unsetenv("ORIGIN")
	})

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BetterAuthSecret != secret {
		t.Fatalf("expected secret from .env, got %q", cfg.BetterAuthSecret)
	}
	if cfg.Origin != "http://localhost:5173" {
		t.Fatalf("expected origin from .env, got %q", cfg.Origin)
	}
}
