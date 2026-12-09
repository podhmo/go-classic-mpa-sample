package actions

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// replaceLabelLinks keeps the legacy quiet-filtering contract: missing,
// archived, wrong-kind, or out-of-scope label ids are simply not linked.
// Links whose labels have since been archived are retained, while active
// links are replaced by the current valid input set.
func replaceLabelLinks(ctx context.Context, table, ownerColumn string, ownerID, wsID int64, kind string, labelIDs []int64) error {
	archivedLabels := model.Query[models.Label]().Where("archived", "=", true).Select("id")
	if _, err := db.Table(table).
		Where(ownerColumn, "=", ownerID).
		WhereNotIn("label_id", archivedLabels).
		Delete(ctx); err != nil {
		return err
	}

	inputIDs := uniqueLabelIDs(labelIDs)
	if len(inputIDs) == 0 {
		return nil
	}
	validIDs, err := model.Query[models.Label]().
		WhereIn("id", inputIDs).
		Where("kind", "=", kind).
		Where("archived", "=", false).
		WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		}).
		Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	if len(validIDs) == 0 {
		return nil
	}

	switch table {
	case "issue_labels":
		return model.Attach(ctx, &models.Issue{ID: ownerID}, "labels", validIDs...)
	case "discussion_labels":
		return model.Attach(ctx, &models.Discussion{ID: ownerID}, "labels", validIDs...)
	default:
		return fmt.Errorf("unknown label link table %q", table)
	}
}

func uniqueLabelIDs(labelIDs []int64) []int64 {
	seen := make(map[int64]bool, len(labelIDs))
	out := make([]int64, 0, len(labelIDs))
	for _, labelID := range labelIDs {
		if seen[labelID] {
			continue
		}
		seen[labelID] = true
		out = append(out, labelID)
	}
	return out
}
