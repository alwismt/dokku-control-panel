package repo_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestAuthPersistenceAndTransactionRollback(t *testing.T) {
	database := testkit.Database(t)
	r := repo.NewAuth(database)
	ctx := context.Background()
	if err := r.CreateAdmin(ctx, "admin", "account", "Admin", "admin@example.test", "hash", 1); err != nil {
		t.Fatal(err)
	}
	user, hash, err := r.Credentials(ctx, "admin@example.test")
	if err != nil || hash != "hash" || user.ID != "admin" {
		t.Fatal(user, hash, err)
	}
	// A conflicting account must roll back the new user and settings together.
	if err := r.CreateAdmin(ctx, "other", "account", "Other", "other@example.test", "hash", 1); err == nil {
		t.Fatal("expected account conflict")
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM "user" WHERE id='other'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial transaction", count, err)
	}
	s := &model.Session{ID: "session", Token: "token", User: user, ExpiresAt: time.Now().Add(time.Hour)}
	if err := r.CreateSession(ctx, s, 1, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	got, err := r.Session(ctx, "token")
	if err != nil || got.User.ID != "admin" {
		t.Fatal(got, err)
	}
	if err := r.ChangePassword(ctx, "admin", "new-hash", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Session(ctx, "token"); err == nil {
		t.Fatal("password change retained old session")
	}
}

func TestServerCredentialsSeparateFromPublicRecords(t *testing.T) {
	r := repo.NewServers(testkit.Database(t))
	ctx := context.Background()
	input := model.ManagedServer{ID: "remote", Name: "Remote", Host: "host.test", Port: 22, Username: "dokku", AuthType: "password", DokkuBin: "/usr/bin/dokku"}
	if err := r.Insert(ctx, input, "encrypted-secret", nil, nil, 1); err != nil {
		t.Fatal(err)
	}
	records, err := r.List(ctx)
	if err != nil || len(records) != 1 {
		t.Fatal(records, err)
	}
	data, _ := json.Marshal(records)
	if strings.Contains(string(data), "secret") {
		t.Fatal(string(data))
	}
	_, _, _, _, cipher, _, _, err := r.EncryptedCredentials(ctx, "remote")
	if err != nil || cipher != "encrypted-secret" {
		t.Fatal(cipher, err)
	}
	if n, err := r.Delete(ctx, "remote"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestMetadataAndJobPersistence(t *testing.T) {
	database := testkit.Database(t)
	ctx := context.Background()
	apps := repo.NewApplications(database)
	name := "Display name"
	input := model.AppMetadata{DisplayName: &name, Tags: []string{"production"}}
	if err := apps.UpsertMetadata(ctx, "demo", input, nil); err != nil {
		t.Fatal(err)
	}
	metadata, err := apps.Metadata(ctx)
	if err != nil || metadata["demo"] == nil || *metadata["demo"].DisplayName != name {
		t.Fatal(metadata, err)
	}
	jobs := repo.NewJobs(database)
	if err := jobs.Insert(ctx, model.OperationJob{ID: "job", ServerID: "remote", Kind: "app.create", ResourceName: "demo", RedirectTo: "/apps/demo"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := jobs.AppendLog(ctx, "job", "progress"); err != nil {
		t.Fatal(err)
	}
	ids, err := jobs.ActiveIDs(ctx, "local")
	if err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	ids, err = jobs.ActiveIDs(ctx, "remote")
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	if err := jobs.Recover(ctx, "job", "interrupted"); err != nil {
		t.Fatal(err)
	}
	job, err := jobs.Get(ctx, "job")
	if err != nil || job.Status != "error" || job.Logs != "progress" || job.FinishedAt == nil {
		t.Fatal(job, err)
	}
}
