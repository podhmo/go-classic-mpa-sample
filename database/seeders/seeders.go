// Package seeders owns reference data the application needs beyond its schema.
package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/database/demoseed"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

var masterLabels = []models.Label{
	{Kind: "issue", Name: "Bug", Color: "#d73a4a"},
	{Kind: "issue", Name: "Documentation", Color: "#1f6feb"},
	{Kind: "issue", Name: "Enhancement", Color: "#a2eeef"},
	{Kind: "issue", Name: "Feature", Color: "#0075ca"},
}

var masterCategories = []models.DiscussionCategory{
	{Name: "Announcements", Slug: "announcements", Description: "Project news and updates.", Format: models.DiscussionFormatOpen},
	{Name: "General", Slug: "general", Description: "Anything about this tracker.", Format: models.DiscussionFormatOpen},
	{Name: "Ideas", Slug: "ideas", Description: "Share ideas for new features.", Format: models.DiscussionFormatOpen},
	{Name: "Q&A", Slug: "qa", Description: "Ask the community — one comment can be marked as the answer.", Format: models.DiscussionFormatQA},
}

// All is the upstream seeder registry. Production startup still applies master
// data automatically for zatudan's store.Open-style operational contract; the
// names primarily serve db:seed and laraveltest.
var All = []laravel.Seeder{
	{Name: "master", Run: EnsureMasterData, WithoutEvents: true},
	{Name: "demo", Run: EnsureDemoData, WithoutEvents: true},
}

// EnsureMasterData inserts the reference rows a usable database needs on
// top of the schema: one initial workspace and the fixed discussion
// categories and shared labels. It is idempotent and deliberately does not
// resurrect a deleted default workspace while other workspaces remain. The
// legacy schema migration still duplicates these rows for its comparison
// corpus; seeders are the production owner.
func EnsureMasterData(ctx context.Context) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		workspaces, err := db.Table("workspaces").Count(ctx)
		if err != nil {
			return err
		}
		if workspaces == 0 {
			workspace := &models.Workspace{Slug: models.DefaultWorkspaceSlug, Name: models.DefaultWorkspaceSlug, Description: "Default workspace."}
			if err := model.Create(ctx, workspace); err != nil {
				return err
			}
		}

		for _, label := range masterLabels {
			exists, err := model.Query[models.Label]().
				WhereNull("workspace_id").
				Where("kind", "=", label.Kind).
				Where("name", "=", label.Name).
				Count(ctx)
			if err != nil {
				return err
			}
			if exists != 0 {
				continue
			}
			label := label
			if err := model.Create(ctx, &label); err != nil {
				return err
			}
		}

		categories, err := db.Table("discussion_categories").Count(ctx)
		if err != nil {
			return err
		}
		if categories != 0 {
			return nil
		}
		for _, category := range masterCategories {
			category := category
			if err := model.Create(ctx, &category); err != nil {
				return err
			}
		}
		return nil
	})
}

// EnsureDemoData applies the opt-in demo corpus through Laravel's database
// context. Production startup and init use this entry point; the plain-SQL
// implementation remains shared with the classic store compatibility wrapper.
func EnsureDemoData(ctx context.Context) error {
	return demoseed.Seed(ctx, db.From(ctx).Pool())
}
