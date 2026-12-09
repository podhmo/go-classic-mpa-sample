// Package labelload reads label projections shared by label management and
// resource forms.
package labelload

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Legacy converts a label model to the legacy view DTO while templates stay
// unchanged.
func Legacy(label *models.Label) *store.Label {
	workspaceID := int64(0)
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return &store.Label{
		ID:          label.ID,
		WorkspaceID: workspaceID,
		Kind:        label.Kind,
		Name:        label.Name,
		Color:       label.Color,
		Version:     label.Version,
		Archived:    label.Archived,
	}
}

// Visible reads labels of one kind visible in a workspace: shared master rows
// plus that workspace's own rows, ordered by name.
func Visible(r *lweb.Request, wsID int64, kind string, archived bool) ([]*store.Label, error) {
	labels, err := model.Query[models.Label]().
		Where("kind", "=", kind).
		Where("archived", "=", archived).
		WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		}).
		OrderBy("name").
		Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]*store.Label, 0, len(labels))
	for i := range labels {
		out = append(out, Legacy(&labels[i]))
	}
	return out, nil
}

// ByID reads one label, archived included.
func ByID(r *lweb.Request, id int64) (*store.Label, error) {
	label, err := model.Find[models.Label](r, id)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return Legacy(&label), nil
}
