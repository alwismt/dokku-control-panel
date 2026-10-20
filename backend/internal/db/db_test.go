package db

import (
	"context"
	"database/sql"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
)

func TestPassphraseMigrationPreservesExistingServers(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	database.SetMaxOpenConns(1)
	_, err = database.Exec(`CREATE TABLE servers (
id text PRIMARY KEY, name text NOT NULL, host text NOT NULL, port integer NOT NULL,
username text NOT NULL, auth_type text NOT NULL, secret_cipher text NOT NULL,
dokku_bin text NOT NULL, created_by text, created_at integer NOT NULL, updated_at integer NOT NULL);
INSERT INTO servers VALUES ('old','Old server','host',22,'dokku','privateKey','existing-cipher','/usr/bin/dokku',NULL,1,1);`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Migrate(context.Background(), database); err != nil {
			t.Fatal(err)
		}
	}
	var cipher string
	var passphrase sql.NullString
	if err := database.QueryRow(`SELECT secret_cipher, passphrase_cipher FROM servers WHERE id='old'`).Scan(&cipher, &passphrase); err != nil {
		t.Fatal(err)
	}
	if cipher != "existing-cipher" || passphrase.Valid {
		t.Fatal("migration changed existing credentials")
	}
	servers, err := repo.NewServers(database).List(context.Background())
	if err != nil || len(servers) != 1 || servers[0].ID != "old" {
		t.Fatalf("listing database without a host key column failed: %#v, %v", servers, err)
	}
}

func TestMigrationDropsHostKeyFingerprintAndPreservesServers(t *testing.T) {
	for _, tc := range []struct {
		name        string
		fingerprint any
	}{{"populated-pin", "SHA256:old-pin"}, {"null-pin", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			database, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			database.SetMaxOpenConns(1)
			_, err = database.Exec(`CREATE TABLE servers (
id text PRIMARY KEY, name text NOT NULL, host text NOT NULL, port integer NOT NULL,
username text NOT NULL, auth_type text NOT NULL, secret_cipher text NOT NULL,
passphrase_cipher text, host_key_fingerprint text,
dokku_bin text NOT NULL, created_by text, created_at integer NOT NULL, updated_at integer NOT NULL);
INSERT INTO servers VALUES ('legacy','Legacy','host',22,'dokku','password','encrypted-secret',NULL,?,'/usr/bin/dokku',NULL,1,1);`, tc.fingerprint)
			if err != nil {
				t.Fatal(err)
			}
			if err := Migrate(context.Background(), database); err != nil {
				t.Fatal(err)
			}
			var columnCount int
			if err := database.QueryRow(`SELECT count(*) FROM pragma_table_info('servers') WHERE name = 'host_key_fingerprint'`).Scan(&columnCount); err != nil {
				t.Fatal(err)
			}
			if columnCount != 0 {
				t.Fatal("host key fingerprint column was not removed")
			}
			servers, err := repo.NewServers(database).List(context.Background())
			if err != nil || len(servers) != 1 || servers[0].ID != "legacy" {
				t.Fatalf("server record was not preserved: %#v, %v", servers, err)
			}
			var secretCipher string
			if err := database.QueryRow(`SELECT secret_cipher FROM servers WHERE id='legacy'`).Scan(&secretCipher); err != nil || secretCipher != "encrypted-secret" {
				t.Fatalf("server credential was not preserved: %q, %v", secretCipher, err)
			}
		})
	}
}
