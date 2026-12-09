package actions

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// IssueInput carries validated form values for create/update. Positive
// ExpectedVersion makes update conditional.
type IssueInput struct {
	Title           string
	Body            string
	LabelIDs        []int64
	ExpectedVersion int64
}

// IssuePatch is a partial issue update. Nil Title/Body leave the stored value
// unchanged; SetLabels controls whether LabelIDs replaces the label set.
type IssuePatch struct {
	Title           *string
	Body            *string
	LabelIDs        []int64
	SetLabels       bool
	ExpectedVersion int64
}

// CreateIssue creates an open issue, replaces its valid label links, and
// records list/workspace-count invalidation hints atomically.
func CreateIssue(ctx context.Context, wsID int64, input IssueInput, authorID int64) (*models.Issue, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Issue, error) {
		issue := &models.Issue{
			WorkspaceID: wsID,
			Title:       input.Title,
			Body:        input.Body,
			Status:      models.IssueStatusOpen,
			AuthorID:    nullableID(authorID),
		}
		if err := model.Create(ctx, issue); err != nil {
			return nil, err
		}
		if err := replaceIssueLabels(ctx, issue.ID, wsID, input.LabelIDs); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindNew, Target: issue.ID}); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.WorkspacesTopic, Kind: events.KindEdit, Target: wsID}); err != nil {
			return nil, err
		}
		return issue, nil
	})
}

// UpdateIssue replaces title/body/labels with legacy optimistic-concurrency
// semantics and records detail/list invalidation hints atomically.
func UpdateIssue(ctx context.Context, id int64, input IssueInput) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := db.Table("issues").Where("id", "=", id)
		if input.ExpectedVersion > 0 {
			query = query.Where("version", "=", input.ExpectedVersion)
		}
		affected, err := query.Update(ctx, db.Values{
			"title":      input.Title,
			"body":       input.Body,
			"version":    db.Raw("version + 1"),
			"updated_at": time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			_, findErr := model.Find[models.Issue](ctx, id)
			if db.IsNotFound(findErr) {
				return sql.ErrNoRows
			}
			if findErr != nil {
				return findErr
			}
			if input.ExpectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}

		issue, err := model.Find[models.Issue](ctx, id)
		if err != nil {
			return err
		}
		if err := replaceIssueLabels(ctx, issue.ID, issue.WorkspaceID, input.LabelIDs); err != nil {
			return err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(issue.ID), Kind: events.KindEdit, Target: issue.ID}); err != nil {
			return err
		}
		return RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindEdit, Target: issue.ID})
	})
}

// PatchIssue applies a partial workspace-scoped update with the legacy API's
// optimistic-concurrency and quiet label-filtering semantics.
func PatchIssue(ctx context.Context, wsID, id int64, patch IssuePatch) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		var title, body any
		if patch.Title != nil {
			title = *patch.Title
		}
		if patch.Body != nil {
			body = *patch.Body
		}
		query := `UPDATE issues SET title = COALESCE(?, title), body = COALESCE(?, body),
			version = version + 1, updated_at = ?
			WHERE id = ? AND workspace_id = ?`
		args := []any{title, body, time.Now().UTC(), id, wsID}
		if patch.ExpectedVersion > 0 {
			query += " AND version = ?"
			args = append(args, patch.ExpectedVersion)
		}
		result, err := db.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := db.Table("issues").Where("id", "=", id).Where("workspace_id", "=", wsID).Count(ctx)
			if err != nil {
				return err
			}
			if exists == 0 {
				return sql.ErrNoRows
			}
			if patch.ExpectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}
		if patch.SetLabels {
			if err := replaceIssueLabels(ctx, id, wsID, patch.LabelIDs); err != nil {
				return err
			}
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(id), Kind: events.KindEdit, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindEdit, Target: id})
	})
}

// DeleteIssue removes an issue and records detail/list/workspace-count
// invalidation hints in the same transaction. Comments and label links are
// removed by the schema's cascades.
func DeleteIssue(ctx context.Context, id int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		issue, err := model.Find[models.Issue](ctx, id)
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &issue); err != nil {
			return err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(issue.ID), Kind: events.KindDelete, Target: issue.ID}); err != nil {
			return err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindDelete, Target: issue.ID}); err != nil {
			return err
		}
		return RecordChange(ctx, events.Change{Topic: events.WorkspacesTopic, Kind: events.KindEdit, Target: issue.WorkspaceID})
	})
}

// SetIssueStatus opens or closes an issue. updated_at only changes when the
// status really changes, matching the legacy no-op-post contract.
func SetIssueStatus(ctx context.Context, id int64, status string) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		result, err := db.Exec(ctx,
			"UPDATE issues SET updated_at = CASE WHEN status != ? THEN ? ELSE updated_at END, status = ? WHERE id = ?",
			status, time.Now().UTC(), status, id)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(id), Kind: events.KindStatus, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindStatus, Target: id})
	})
}

// replaceIssueLabels keeps the legacy quiet-filtering contract: missing,
// archived, wrong-kind, or out-of-scope label ids are simply not linked.
func replaceIssueLabels(ctx context.Context, issueID, wsID int64, labelIDs []int64) error {
	if _, err := db.Exec(ctx,
		"DELETE FROM issue_labels WHERE issue_id = ? AND label_id NOT IN (SELECT id FROM labels WHERE archived = 1)",
		issueID); err != nil {
		return err
	}
	for _, labelID := range labelIDs {
		if _, err := db.Exec(ctx,
			`INSERT OR IGNORE INTO issue_labels(issue_id, label_id)
				SELECT ?, id FROM labels WHERE id = ? AND kind = 'issue' AND archived = 0
				AND (workspace_id IS NULL OR workspace_id = ?)`,
			issueID, labelID, wsID); err != nil {
			return err
		}
	}
	return nil
}
