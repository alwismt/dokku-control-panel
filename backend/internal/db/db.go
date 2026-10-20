package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

func Open(ctx context.Context, databaseURL string) (*sql.DB, error) {
	dsn := normalize(databaseURL)
	if dsn != ":memory:" && !strings.HasPrefix(dsn, "file::memory:") {
		path := strings.TrimPrefix(dsn, "file:")
		if i := strings.IndexAny(path, "?"); i >= 0 {
			path = path[:i]
		}
		if path != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, err
			}
		}
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;`); err != nil {
		db.Close()
		return nil, err
	}
	if err := Migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func normalize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return filepath.Join("data", "dokku-panel.db")
	}
	if strings.HasPrefix(s, "sqlite://") {
		return strings.TrimPrefix(s, "sqlite://")
	}
	if strings.HasPrefix(s, "sqlite:") {
		return strings.TrimPrefix(s, "sqlite:")
	}
	return s
}

func Migrate(ctx context.Context, db *sql.DB) error {
	for _, stmt := range schemaStatements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// Existing databases predate optional encrypted SSH key passphrases.
	var hasPassphrase int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('servers') WHERE name = 'passphrase_cipher'`).Scan(&hasPassphrase); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if hasPassphrase == 0 {
		if _, err := db.ExecContext(ctx, `ALTER TABLE servers ADD COLUMN passphrase_cipher text`); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	var hasHostKeyFingerprint int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('servers') WHERE name = 'host_key_fingerprint'`).Scan(&hasHostKeyFingerprint); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if hasHostKeyFingerprint != 0 {
		if _, err := db.ExecContext(ctx, `ALTER TABLE servers DROP COLUMN host_key_fingerprint`); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS "user" (
  id text PRIMARY KEY,
  name text NOT NULL,
  email text NOT NULL UNIQUE,
  email_verified integer NOT NULL DEFAULT 0,
  image text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  role text NOT NULL DEFAULT 'admin'
);`,
	`CREATE TABLE IF NOT EXISTS session (
  id text PRIMARY KEY,
  expires_at integer NOT NULL,
  token text NOT NULL UNIQUE,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL,
  ip_address text,
  user_agent text,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE
);`,
	`CREATE INDEX IF NOT EXISTS session_userId_idx ON session(user_id);`,
	`CREATE TABLE IF NOT EXISTS account (
  id text PRIMARY KEY,
  account_id text NOT NULL,
  provider_id text NOT NULL,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  access_token text,
  refresh_token text,
  id_token text,
  access_token_expires_at integer,
  refresh_token_expires_at integer,
  scope text,
  password text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL
);`,
	`CREATE INDEX IF NOT EXISTS account_userId_idx ON account(user_id);`,
	`CREATE TABLE IF NOT EXISTS verification (
  id text PRIMARY KEY,
  identifier text NOT NULL,
  value text NOT NULL,
  expires_at integer NOT NULL,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer))
);`,
	`CREATE INDEX IF NOT EXISTS verification_identifier_idx ON verification(identifier);`,
	`CREATE TABLE IF NOT EXISTS activity_logs (
  id text PRIMARY KEY,
  action text NOT NULL,
  resource_type text NOT NULL,
  resource_name text,
  user_id text,
  user_email text,
  result text NOT NULL,
  message text,
  metadata text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer))
);`,
	`CREATE INDEX IF NOT EXISTS activity_logs_created_at_idx ON activity_logs(created_at);`,
	`CREATE INDEX IF NOT EXISTS activity_logs_resource_idx ON activity_logs(resource_type, resource_name);`,
	`CREATE INDEX IF NOT EXISTS activity_logs_user_idx ON activity_logs(user_id);`,
	`CREATE TABLE IF NOT EXISTS deployment_history (
  id text PRIMARY KEY,
  app_name text NOT NULL,
  status text NOT NULL,
  source text NOT NULL DEFAULT 'unknown',
  commit_sha text,
  commit_message text,
  triggered_by text,
  started_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  finished_at integer,
  metadata text
);`,
	`CREATE INDEX IF NOT EXISTS deployment_history_app_idx ON deployment_history(app_name, started_at);`,
	`CREATE TABLE IF NOT EXISTS application_metadata (
  app_name text PRIMARY KEY,
  display_name text,
  description text,
  notes text,
  tags text,
  created_by text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer))
);`,
	`CREATE TABLE IF NOT EXISTS settings (
  key text PRIMARY KEY,
  value text NOT NULL,
  updated_by text,
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer))
);`,
	`CREATE TABLE IF NOT EXISTS servers (
  id text PRIMARY KEY,
  name text NOT NULL,
  host text NOT NULL,
  port integer NOT NULL DEFAULT 22,
  username text NOT NULL,
  auth_type text NOT NULL,
  secret_cipher text NOT NULL,
  passphrase_cipher text,
  dokku_bin text NOT NULL DEFAULT '/usr/bin/dokku',
  created_by text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer))
);`,
	`CREATE INDEX IF NOT EXISTS servers_host_idx ON servers(host);`,
	`CREATE TABLE IF NOT EXISTS operation_jobs (
  id text PRIMARY KEY,
  server_id text NOT NULL,
  kind text NOT NULL,
  plugin text,
  resource_name text NOT NULL,
  status text NOT NULL DEFAULT 'queued',
  phase text NOT NULL DEFAULT 'queued',
  logs text NOT NULL DEFAULT '',
  error text,
  redirect_to text NOT NULL,
  created_by text,
  created_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  updated_at integer NOT NULL DEFAULT (cast(unixepoch('subsecond') * 1000 as integer)),
  finished_at integer
);`,
	`CREATE INDEX IF NOT EXISTS operation_jobs_server_status_idx ON operation_jobs(server_id, status);`,
	`CREATE INDEX IF NOT EXISTS operation_jobs_lookup_idx ON operation_jobs(server_id, kind, plugin, resource_name, status);`,
}
