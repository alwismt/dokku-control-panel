package testkit

import (
	"context"
	"database/sql"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/db"
)

func Database(t testing.TB) *sql.DB {
	t.Helper()
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}
