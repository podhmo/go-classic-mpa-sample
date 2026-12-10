package actions

import (
	"context"
	"database/sql"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// LabelInput carries validated form values for create/update. Positive
// ExpectedVersion makes update conditional.
type LabelInput struct {
	Name            string
	Color           string
	ExpectedVersion int64
}

func nullableID(wsID int64) *int64 {
	if wsID == 0 {
		return nil
	}
	return &wsID
}

// CreateLabel inserts a label, or restores an archived label in the same
// kind/scope with the newly submitted color.
func CreateLabel(ctx context.Context, wsID int64, kind string, input LabelInput) (*models.Label, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Label, error) {
		label, created, err := model.FirstOrCreate[models.Label](ctx, db.Values{
			"kind":         kind,
			"name":         input.Name,
			"workspace_id": nullableID(wsID),
		}, db.Values{
			"color":    input.Color,
			"archived": false,
		})
		if err != nil {
			if db.IsUniqueViolation(err) {
				return nil, ErrDuplicateLabel
			}
			return nil, err
		}
		if created {
			return &label, nil
		}
		if !label.Archived {
			return nil, ErrDuplicateLabel
		}

		if err := model.Update(ctx, &label, db.Values{
			"color":    input.Color,
			"archived": false,
			"version":  db.Raw("version + 1"),
		}); err != nil {
			if db.IsUniqueViolation(err) {
				return nil, ErrDuplicateLabel
			}
			return nil, err
		}
		return &label, nil
	})
}

// UpdateLabel replaces a label's mutable fields. Positive ExpectedVersion
// makes the write conditional, matching the legacy optimistic-concurrency
// contract while the surrounding query executes through Laravel's context.
func UpdateLabel(ctx context.Context, id int64, input LabelInput) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := model.Query[models.Label]().WhereEq("id", id).
			When(input.ExpectedVersion > 0, func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
				return q.WhereEq("version", input.ExpectedVersion)
			})
		affected, err := query.Update(ctx, db.Values{
			"name":    input.Name,
			"color":   input.Color,
			"version": db.Raw("version + 1"),
		})
		if db.IsUniqueViolation(err) {
			return ErrDuplicateLabel
		}
		if err != nil {
			return err
		}
		if affected != 0 {
			return nil
		}

		_, err = model.Find[models.Label](ctx, id)
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}
		if input.ExpectedVersion > 0 {
			return ErrVersionConflict
		}
		return sql.ErrNoRows
	})
}

// ArchiveLabel changes whether a label appears in pickers while preserving
// its existing issue/discussion attachments.
func ArchiveLabel(ctx context.Context, id int64, archived bool) error {
	label, err := model.Find[models.Label](ctx, id)
	if db.IsNotFound(err) {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if err := model.Update(ctx, &label, db.Values{"archived": archived}); err != nil {
		if db.IsUniqueViolation(err) {
			return ErrDuplicateLabel
		}
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		return err
	}
	return nil
}
