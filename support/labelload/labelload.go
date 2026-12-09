// Package labelload reads label projections shared by label management and
// resource forms.
package labelload

import (
	"context"
	"database/sql"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Visible reads labels of one kind visible in a workspace: shared master rows
// plus that workspace's own rows, ordered by name.
func Visible(ctx context.Context, wsID int64, kind string, archived bool) ([]*models.Label, error) {
	labels, err := model.Query[models.Label]().
		Where("kind", "=", kind).
		Where("archived", "=", archived).
		WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		}).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*models.Label, 0, len(labels))
	for i := range labels {
		out = append(out, &labels[i])
	}
	return out, nil
}

// ByID reads one label, archived included.
func ByID(ctx context.Context, id int64) (*models.Label, error) {
	label, err := model.Find[models.Label](ctx, id)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &label, nil
}

// ByName reads one visible label by exact name, preferring the workspace's
// own row over a shared master row as the legacy lookup did.
func ByName(ctx context.Context, wsID int64, kind, name string) (*models.Label, error) {
	label, err := model.Query[models.Label]().
		Where("archived", "=", false).
		Where("kind", "=", kind).
		Where("name", "=", name).
		WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		}).
		OrderByRaw("(workspace_id IS NULL), id").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &label, nil
}
