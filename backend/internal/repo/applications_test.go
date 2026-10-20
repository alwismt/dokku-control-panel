package repo_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestMetadataForApp(t *testing.T) {
	database := testkit.Database(t)
	apps := repo.NewApplications(database)
	ctx := context.Background()
	display, description, notes := "Display", "Description", "Notes"
	for name, input := range map[string]model.AppMetadata{
		"selected":  {DisplayName: &display, Description: &description, Notes: &notes, Tags: []string{"production"}},
		"unrelated": {Tags: []string{"other"}},
		"null-tags": {Tags: nil},
	} {
		if err := apps.UpsertMetadata(ctx, name, input, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(`INSERT INTO application_metadata(app_name) VALUES('sql-null')`); err != nil {
		t.Fatal(err)
	}
	all, err := apps.Metadata(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name := range all {
		got, err := apps.MetadataForApp(ctx, name)
		if err != nil || !reflect.DeepEqual(got, all[name]) {
			t.Fatalf("%s: got %#v, want %#v, err %v", name, got, all[name], err)
		}
	}
	missing, err := apps.MetadataForApp(ctx, "missing")
	if err != nil || missing != nil {
		t.Fatalf("missing metadata %v, %v", missing, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := apps.MetadataForApp(canceled, "selected"); err == nil {
		t.Fatal("ignored cancellation")
	}
}
