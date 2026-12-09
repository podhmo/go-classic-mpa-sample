package seeders

import (
	"context"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

func openTestDatabase(t *testing.T) context.Context {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := store.FromDB(database.Pool()); err != nil {
		database.Close()
		t.Fatalf("FromDB: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return database.Context(context.Background())
}

func TestEnsureMasterDataSeedsWorkspaceAndCategoriesIdempotently(t *testing.T) {
	ctx := openTestDatabase(t)
	for i := 0; i < 2; i++ {
		if err := EnsureMasterData(ctx); err != nil {
			t.Fatalf("EnsureMasterData %d: %v", i, err)
		}
	}

	workspace, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(ctx)
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	if workspace.Name != "default" || workspace.Description != "Default workspace." {
		t.Fatalf("workspace = %+v", workspace)
	}
	labelCount, err := db.Table("labels").Count(ctx)
	if err != nil {
		t.Fatalf("count labels: %v", err)
	}
	if labelCount != len(masterLabels) {
		t.Fatalf("labels = %d, want %d", labelCount, len(masterLabels))
	}
	for _, want := range masterLabels {
		got, err := model.Query[models.Label]().WhereNull("workspace_id").Where("kind", "=", want.Kind).Where("name", "=", want.Name).First(ctx)
		if err != nil {
			t.Fatalf("label %q: %v", want.Name, err)
		}
		if got.Color != want.Color || got.Archived {
			t.Fatalf("label %q = %+v", want.Name, got)
		}
	}

	count, err := db.Table("discussion_categories").Count(ctx)
	if err != nil {
		t.Fatalf("count categories: %v", err)
	}
	if count != len(masterCategories) {
		t.Fatalf("categories = %d, want %d", count, len(masterCategories))
	}
	for _, want := range masterCategories {
		got, err := model.Query[models.DiscussionCategory]().Where("slug", "=", want.Slug).First(ctx)
		if err != nil {
			t.Fatalf("category %q: %v", want.Slug, err)
		}
		if got.Name != want.Name || got.Format != want.Format || got.Description != want.Description {
			t.Fatalf("category %q = %+v, want %+v", want.Slug, got, want)
		}
	}
}

func TestEnsureMasterDataRestoresMissingSharedLabelsWithoutDuplicating(t *testing.T) {
	ctx := openTestDatabase(t)
	if _, err := db.Exec(ctx, "DELETE FROM labels"); err != nil {
		t.Fatalf("clear labels: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := EnsureMasterData(ctx); err != nil {
			t.Fatalf("EnsureMasterData %d: %v", i, err)
		}
	}
	count, err := db.Table("labels").Count(ctx)
	if err != nil {
		t.Fatalf("count labels: %v", err)
	}
	if count != len(masterLabels) {
		t.Fatalf("labels = %d, want %d", count, len(masterLabels))
	}
}

func TestEnsureMasterDataDoesNotResurrectDefaultWorkspace(t *testing.T) {
	ctx := openTestDatabase(t)
	if _, err := db.Exec(ctx, "DELETE FROM workspaces"); err != nil {
		t.Fatalf("clear workspaces: %v", err)
	}
	other := &models.Workspace{Slug: "other", Name: "Other"}
	if err := model.Create(ctx, other); err != nil {
		t.Fatalf("create other workspace: %v", err)
	}
	if err := EnsureMasterData(ctx); err != nil {
		t.Fatalf("EnsureMasterData: %v", err)
	}
	count, err := db.Table("workspaces").Count(ctx)
	if err != nil {
		t.Fatalf("count workspaces: %v", err)
	}
	if count != 1 {
		t.Fatalf("workspaces = %d, want existing workspace only", count)
	}
}
