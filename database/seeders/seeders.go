// Package seeders owns reference data the application needs beyond its schema.
package seeders

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

var masterCategories = []models.DiscussionCategory{
	{Name: "Announcements", Slug: "announcements", Description: "Project news and updates.", Format: models.DiscussionFormatOpen},
	{Name: "General", Slug: "general", Description: "Anything about this tracker.", Format: models.DiscussionFormatOpen},
	{Name: "Ideas", Slug: "ideas", Description: "Share ideas for new features.", Format: models.DiscussionFormatOpen},
	{Name: "Q&A", Slug: "qa", Description: "Ask the community — one comment can be marked as the answer.", Format: models.DiscussionFormatQA},
}

// EnsureMasterData inserts the reference rows a usable database needs on
// top of the schema: one initial workspace and the fixed discussion
// categories. It is idempotent and deliberately does not resurrect a
// deleted default workspace while other workspaces remain. Shared labels
// are schema data inserted by the legacy schema migration.
func EnsureMasterData(ctx context.Context) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		workspaces, err := db.Table("workspaces").Count(ctx)
		if err != nil {
			return err
		}
		if workspaces == 0 {
			workspace := &models.Workspace{Slug: "default", Name: "default", Description: "Default workspace."}
			if err := model.Create(ctx, workspace); err != nil {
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
