package seeders

import (
	"context"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/passwordauth"
)

func openTestDatabase(t *testing.T) context.Context {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := (db.Migrator{DB: database, Migrations: migrations.SchemaBaseline}).Migrate(context.Background()); err != nil {
		database.Close()
		t.Fatalf("migrate schema baseline: %v", err)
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
	if _, err := factories.Workspace.Create(ctx, func(workspace *models.Workspace) {
		workspace.Slug = "other"
		workspace.Name = "Other"
	}); err != nil {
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

func TestEnsureDemoDataSeedsDemoCorpusIdempotently(t *testing.T) {
	ctx := openTestDatabase(t)
	if err := EnsureMasterData(ctx); err != nil {
		t.Fatalf("EnsureMasterData: %v", err)
	}
	if err := EnsureDemoData(ctx); err != nil {
		t.Fatalf("EnsureDemoData first: %v", err)
	}
	count := func(table string) int {
		t.Helper()
		n, err := db.Table(table).Count(ctx)
		if err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	issues := count("issues")
	discussions := count("discussions")
	if issues == 0 || discussions == 0 {
		t.Fatalf("demo corpus missing: issues=%d discussions=%d", issues, discussions)
	}
	demoUsers, err := db.Table("users").Where("name", "=", "demo").Count(ctx)
	if err != nil {
		t.Fatalf("count demo user: %v", err)
	}
	if demoUsers != 1 {
		t.Fatalf("demo users = %d, want 1", demoUsers)
	}

	issue, err := model.Query[models.Issue]().With("labels").Where("title", "=", "Crash when opening an empty project").First(ctx)
	if err != nil {
		t.Fatalf("seeded issue: %v", err)
	}
	if issue.Status != models.IssueStatusOpen || len(issue.Labels) != 1 || issue.Labels[0].Name != "Bug" || issue.CreatedAt.IsZero() || issue.UpdatedAt.IsZero() {
		t.Fatalf("seeded issue projection = %+v", issue)
	}
	qa, err := model.Query[models.Discussion]().WithExists("answer_threads").Where("title", "=", "Why is my CSV export empty?").First(ctx)
	if err != nil {
		t.Fatalf("seeded qa discussion: %v", err)
	}
	if !qa.Answered || !qa.UpdatedAt.After(qa.CreatedAt) {
		t.Fatalf("seeded qa discussion = %+v", qa)
	}
	demo, err := model.Query[models.User]().Where("name", "=", "demo").First(ctx)
	if err != nil {
		t.Fatalf("demo user: %v", err)
	}
	if demo.Password == nil || !passwordauth.VerifyBcryptPassword("demo", *demo.Password) {
		t.Fatal("demo user password is not the runtime bcrypt demo hash")
	}

	if err := EnsureDemoData(ctx); err != nil {
		t.Fatalf("EnsureDemoData second: %v", err)
	}
	if got := count("issues"); got != issues {
		t.Fatalf("issues changed after re-seed: %d -> %d", issues, got)
	}
	if got := count("discussions"); got != discussions {
		t.Fatalf("discussions changed after re-seed: %d -> %d", discussions, got)
	}
}
