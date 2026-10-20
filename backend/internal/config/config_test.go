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
	if cfg.Origin != "http://127.0.0.1:7290" {
		t.Fatalf("origin default: %q", cfg.Origin)
	}
	if cfg.Port != 7290 || cfg.Host != "127.0.0.1" {
		t.Fatalf("host/port: %s:%d", cfg.Host, cfg.Port)
	}
	if cfg.SSHMaxSessions != 10 {
		t.Fatalf("SSH max sessions default: %d", cfg.SSHMaxSessions)
	}
}

func TestLoadFromEnvSSHMaxSessions(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int
		bad   bool
	}{
		{value: "", want: 10},
		{value: "4", want: 4},
		{value: "1", want: 1},
		{value: "10", want: 10},
		{value: "0", bad: true},
		{value: "11", bad: true},
		{value: "x", bad: true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			cfg, err := LoadFromEnv(func(key string) string {
				switch key {
				case "BETTER_AUTH_SECRET":
					return "01234567890123456789012345678901"
				case "SSH_MAX_SESSIONS":
					return tc.value
				}
				return ""
			})
			if tc.bad {
				if err == nil {
					t.Fatal("expected invalid SSH_MAX_SESSIONS error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.SSHMaxSessions != tc.want {
				t.Fatalf("got SSH_MAX_SESSIONS %d, want %d", cfg.SSHMaxSessions, tc.want)
			}
		})
	}
}

func TestLoadMissingDotEnvOK(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	t.Setenv("BETTER_AUTH_SECRET", "01234567890123456789012345678901")
	t.Setenv("ORIGIN", "http://localhost:7290")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Origin != "http://localhost:7290" {
		t.Fatalf("got origin %q", cfg.Origin)
	}
}

func TestLoadDotEnvDoesNotOverwriteExistingEnv(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	envPath := filepath.Join(dir, ".env")
	content := "BETTER_AUTH_SECRET=from-dotenv-file-must-be-32chars!!\nORIGIN=http://from-dotenv:5173\nPORT=9100\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("BETTER_AUTH_SECRET", "from-process-env-must-be-32chars!!")
	t.Setenv("PORT", "9123")
	t.Setenv("ORIGIN", "http://localhost:7290")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9123 {
		t.Fatalf("PORT env should win, got %d", cfg.Port)
	}
	if cfg.BetterAuthSecret != "from-process-env-must-be-32chars!!" {
		t.Fatalf("env should win over .env, got %q", cfg.BetterAuthSecret)
	}
	if cfg.Origin != "http://localhost:7290" {
		t.Fatalf("ORIGIN env should win, got %q", cfg.Origin)
	}
}

func TestLoadReadsDotEnvWhenUnset(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	secret := "from-dotenv-only-value-32chars!!!"
	content := "BETTER_AUTH_SECRET=" + secret + "\nORIGIN=http://localhost:5173\nPORT=9100\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Clear so dotenv can populate (t.Setenv with empty may still "set" the key).
	t.Setenv("PORT", "")
	os.Unsetenv("PORT")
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
	if cfg.Port != 9100 {
		t.Fatalf("expected port from .env, got %d", cfg.Port)
	}
	if cfg.BetterAuthSecret != secret {
		t.Fatalf("expected secret from .env, got %q", cfg.BetterAuthSecret)
	}
	if cfg.Origin != "http://localhost:5173" {
		t.Fatalf("expected origin from .env, got %q", cfg.Origin)
	}
}

func TestLoadFromEnvPort(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        int
		invalid     bool
	}{
		{name: "unset", want: 7290},
		{name: "whitespace", value: "  ", want: 7290},
		{name: "override", value: "7311", want: 7311},
		{name: "trimmed override", value: " 7311 ", want: 7311},
		{name: "maximum", value: "65535", want: 65535},
		{name: "zero", value: "0", invalid: true},
		{name: "negative", value: "-1", invalid: true},
		{name: "out of range", value: "65536", invalid: true},
		{name: "non-numeric", value: "invalid", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := LoadFromEnv(func(key string) string {
				switch key {
				case "BETTER_AUTH_SECRET":
					return "01234567890123456789012345678901"
				case "PORT":
					return tc.value
				}
				return ""
			})
			if tc.invalid {
				if err == nil {
					t.Fatal("expected invalid PORT error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Port != tc.want {
				t.Fatalf("got port %d, want %d", cfg.Port, tc.want)
			}
		})
	}
}
