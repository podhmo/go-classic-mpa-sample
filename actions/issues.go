package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// CreateIssue creates an open issue, replaces its valid label links, and
// records list/workspace-count invalidation hints atomically.
func CreateIssue(ctx context.Context, wsID int64, input store.IssueInput, authorID int64) (*models.Issue, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Issue, error) {
		issue := &models.Issue{
			WorkspaceID: wsID,
			Title:       input.Title,
			Body:        input.Body,
			Status:      store.StatusOpen,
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
