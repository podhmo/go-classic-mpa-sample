package actions

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// CreateComment appends a comment, bumps the issue's activity timestamp, and
// records the detail invalidation hint atomically.
func CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (*models.Comment, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Comment, error) {
		if _, err := model.Find[models.Issue](ctx, issueID); db.IsNotFound(err) {
			return nil, store.ErrNotFound
		} else if err != nil {
			return nil, err
		}

		comment := &models.Comment{IssueID: issueID, Body: body, AuthorID: nullableID(authorID)}
		if err := model.Create(ctx, comment); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "UPDATE issues SET updated_at = ? WHERE id = ?", comment.CreatedAt, issueID); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindComment, Target: comment.ID}); err != nil {
			return nil, err
		}
		return comment, nil
	})
}

// UpdateComment replaces a comment body, stamping edited_at only when the
// text changed, with legacy optimistic-concurrency semantics.
func UpdateComment(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := db.Table("comments").Where("id", "=", commentID).Where("issue_id", "=", issueID)
		if expectedVersion > 0 {
			query = query.Where("version", "=", expectedVersion)
		}
		affected, err := query.Update(ctx, db.Values{
			"body":      body,
			"version":   db.Raw("version + 1"),
			"edited_at": db.Raw("CASE WHEN body != ? THEN ? ELSE edited_at END", body, time.Now().UTC()),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := db.Table("comments").Where("id", "=", commentID).Where("issue_id", "=", issueID).Count(ctx)
			if err != nil {
				return err
			}
			if exists == 0 {
				return store.ErrNotFound
			}
			if expectedVersion > 0 {
				return store.ErrVersionConflict
			}
			return store.ErrNotFound
		}
		return RecordChange(ctx, events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindComment, Target: commentID})
	})
}

// DeleteComment permanently removes a comment and records its remove hint in
// the same transaction.
func DeleteComment(ctx context.Context, issueID, commentID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		result, err := db.Exec(ctx, "DELETE FROM comments WHERE id = ? AND issue_id = ?", commentID, issueID)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return store.ErrNotFound
		}
		return RecordChange(ctx, events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindRemove, Target: commentID})
	})
}

// SetCommentHidden minimizes a comment with a required reason, or restores
// it when reason is empty. Moderation does not bump the parent issue's
// activity timestamp.
func SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	if reason != "" && !store.ValidHideReason(reason) {
		return store.ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		var result sql.Result
		var err error
		if reason == "" {
			result, err = db.Exec(ctx,
				"UPDATE comments SET hidden_at = NULL, hidden_reason = NULL WHERE id = ? AND issue_id = ?",
				commentID, issueID)
		} else {
			result, err = db.Exec(ctx,
				"UPDATE comments SET hidden_at = ?, hidden_reason = ? WHERE id = ? AND issue_id = ?",
				time.Now().UTC(), reason, commentID, issueID)
		}
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return store.ErrNotFound
		}
		return RecordChange(ctx, events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindComment, Target: commentID})
	})
}
