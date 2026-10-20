package config

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL      string
	Origin           string
	BetterAuthSecret string
	DokkuBin         string
	ExecutorSocket   string
	SSHMaxSessions   int
	SetupTokenFile   string
	UseFixtures      bool
	Host             string
	Port             int
}

// Load reads configuration from the process environment after optionally loading
// a .env file from the current working directory. Existing environment variables
// always take precedence; a missing .env is ignored. Secret values are never logged.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	return LoadFromEnv(os.Getenv)
}

func LoadFromEnv(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:    strings.TrimSpace(getenv("DATABASE_URL")),
		Origin:         strings.TrimRight(strings.TrimSpace(getenv("ORIGIN")), "/"),
		DokkuBin:       strings.TrimSpace(getenv("DOKKU_BIN")),
		ExecutorSocket: strings.TrimSpace(getenv("EXECUTOR_SOCKET")),
		SetupTokenFile: strings.TrimSpace(getenv("SETUP_TOKEN_FILE")),
		Host:           strings.TrimSpace(getenv("HOST")),
		Port:           7290,
		SSHMaxSessions: 10,
		UseFixtures:    strings.EqualFold(strings.TrimSpace(getenv("USE_FIXTURES")), "true"),
	}
	cfg.BetterAuthSecret = getenv("BETTER_AUTH_SECRET")
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = filepath.Join("data", "dokku-panel.db")
	}
	if cfg.Origin == "" {
		cfg.Origin = "http://127.0.0.1:7290"
	}
	if len(cfg.BetterAuthSecret) < 32 {
		return cfg, errors.New("BETTER_AUTH_SECRET must be at least 32 characters")
	}
	if cfg.DokkuBin == "" {
		cfg.DokkuBin = "/usr/bin/dokku"
	}
	if cfg.SetupTokenFile == "" {
		cfg.SetupTokenFile = filepath.Join("data", "setup.token")
	}
	if raw := strings.TrimSpace(getenv("SSH_MAX_SESSIONS")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 10 {
			return cfg, errors.New("SSH_MAX_SESSIONS must be an integer from 1 to 10")
		}
		cfg.SSHMaxSessions = limit
	}
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if p := strings.TrimSpace(getenv("PORT")); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return cfg, errors.New("PORT must be a valid TCP port")
		}
		cfg.Port = port
	}
	if cfg.Host != "" {
		if ip := net.ParseIP(cfg.Host); ip == nil && cfg.Host != "localhost" {
			return cfg, errors.New("HOST must be an IP address or localhost")
		}
	}
	return cfg, nil
}

func (c Config) Addr() string        { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
func (c Config) SecureCookies() bool { return strings.HasPrefix(strings.ToLower(c.Origin), "https://") }
