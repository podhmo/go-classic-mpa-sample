package actions

import (
	"context"
	"database/sql"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// WorkspaceInput carries validated form values for creation. An empty Name
// falls back to the slug.
type WorkspaceInput struct {
	Slug        string
	Name        string
	Description string
}

// CreateWorkspace creates a workspace and its invalidation hint atomically.
func CreateWorkspace(ctx context.Context, input WorkspaceInput) (*models.Workspace, error) {
	name := input.Name
	if name == "" {
		name = input.Slug
	}

	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Workspace, error) {
		workspace := &models.Workspace{Slug: input.Slug, Name: name, Description: input.Description}
		if err := model.Create(ctx, workspace); err != nil {
			if db.IsUniqueViolation(err) {
				return nil, ErrDuplicateSlug
			}
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindNew, Target: workspace.ID}); err != nil {
			return nil, err
		}
		return workspace, nil
	})
}

// DeleteWorkspace deletes a workspace and records the invalidation hint in
// the same transaction. Content rows are removed by the schema's cascades.
func DeleteWorkspace(ctx context.Context, slug string) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		workspace, err := model.Query[models.Workspace]().Scope(models.WorkspaceWithSlug(slug)).First(ctx)
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}

		count, err := model.Query[models.Workspace]().Count(ctx)
		if err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastWorkspace
		}
		if err := model.Delete(ctx, &workspace); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindDelete, Target: workspace.ID})
	})
}
