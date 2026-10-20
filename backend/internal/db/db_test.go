package db

import (
	"context"
	"database/sql"
	"testing"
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
}
