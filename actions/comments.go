package actions

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
)

func issueCommentQuery(issueID int64) *model.Builder[models.Comment] {
	return model.Related[models.Comment](&models.Issue{ID: issueID}, "comments")
}

// CreateComment appends a comment, bumps the issue's activity timestamp, and
// records the detail invalidation hint atomically.
func CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (*models.Comment, error) {
	return CreateCommentWithCause(ctx, issueID, body, authorID, "")
}

// CreateCommentWithCause is CreateComment with an opaque client mutation token
// copied into the resulting change hint. The token is correlation metadata,
// not authentication.
func CreateCommentWithCause(ctx context.Context, issueID int64, body string, authorID int64, cause string) (*models.Comment, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Comment, error) {
		issue, err := model.Find[models.Issue](ctx, issueID)
		if db.IsNotFound(err) {
			return nil, sql.ErrNoRows
		}
		if err != nil {
			return nil, err
		}

		comment := &models.Comment{Body: body, AuthorID: nullableID(authorID)}
		if err := model.CreateRelated(ctx, &issue, comment, "comments"); err != nil {
			return nil, err
		}
		if err := model.Update(ctx, &issue, db.Values{"updated_at": comment.CreatedAt}); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssueTopic(issueID), Kind: liveupdates.KindComment, Target: comment.ID, Cause: cause}); err != nil {
			return nil, err
		}
		return comment, nil
	})
}

// UpdateComment replaces a comment body, stamping edited_at only when the
// text changed, with legacy optimistic-concurrency semantics.
func UpdateComment(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := issueCommentQuery(issueID).
			WhereEq("id", commentID).
			When(expectedVersion > 0, func(q *model.Builder[models.Comment]) *model.Builder[models.Comment] {
				return q.WhereEq("version", expectedVersion)
			})
		affected, err := query.Update(ctx, db.Values{
			"body":      body,
			"version":   db.Raw("version + 1"),
			"edited_at": db.Raw("CASE WHEN body != ? THEN ? ELSE edited_at END", body, time.Now().UTC()),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := issueCommentQuery(issueID).WhereEq("id", commentID).Exists(ctx)
			if err != nil {
				return err
			}
			if !exists {
				return sql.ErrNoRows
			}
			if expectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssueTopic(issueID), Kind: liveupdates.KindComment, Target: commentID})
	})
}

// DeleteComment permanently removes a comment and records its remove hint in
// the same transaction.
func DeleteComment(ctx context.Context, issueID, commentID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		affected, err := issueCommentQuery(issueID).WhereEq("id", commentID).Delete(ctx)
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssueTopic(issueID), Kind: liveupdates.KindRemove, Target: commentID})
	})
}

// SetCommentHidden minimizes a comment with a required reason, or restores
// it when reason is empty. Moderation does not bump the parent issue's
// activity timestamp.
func SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	return SetCommentHiddenWithCause(ctx, issueID, commentID, reason, "")
}

// SetCommentHiddenWithCause is SetCommentHidden with an opaque client mutation
// token copied into the resulting change hint. The token is correlation
// metadata, not authentication.
func SetCommentHiddenWithCause(ctx context.Context, issueID, commentID int64, reason string, cause string) error {
	if reason != "" && !moderation.ValidHideReason(reason) {
		return ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		values := db.Values{"hidden_at": nil, "hidden_reason": nil}
		if reason != "" {
			values["hidden_at"] = time.Now().UTC()
			values["hidden_reason"] = reason
		}
		affected, err := issueCommentQuery(issueID).WhereEq("id", commentID).Update(ctx, values)
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssueTopic(issueID), Kind: liveupdates.KindComment, Target: commentID, Cause: cause})
	})
}
