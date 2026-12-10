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

func discussionThreadQuery(discussionID int64) *model.Builder[models.DiscussionThread] {
	return model.Related[models.DiscussionThread](&models.Discussion{ID: discussionID}, "threads")
}

// UpdateDiscussionThread replaces a thread body, stamping edited_at only when
// the text changed, with legacy optimistic-concurrency semantics.
func UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := discussionThreadQuery(discussionID).
			WhereEq("id", threadID).
			When(expectedVersion > 0, func(q *model.Builder[models.DiscussionThread]) *model.Builder[models.DiscussionThread] {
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
			exists, err := discussionThreadQuery(discussionID).WhereEq("id", threadID).Exists(ctx)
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
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindThread, Target: threadID})
	})
}

// DeleteDiscussionThread removes a thread and its replies through the schema
// cascade. Deleting a marked answer also invalidates the discussion list.
func DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		thread, err := discussionThreadQuery(discussionID).
			Find(ctx, threadID)
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &thread); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindRemove, Target: threadID}); err != nil {
			return err
		}
		if thread.IsAnswer {
			return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindEdit, Target: discussionID})
		}
		return nil
	})
}

// SetDiscussionThreadHidden minimizes a thread or restores it when reason is
// empty. Replies stay visible because they are independent posts.
func SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	if reason != "" && !moderation.ValidHideReason(reason) {
		return ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		values := db.Values{"hidden_at": nil, "hidden_reason": nil}
		if reason != "" {
			values["hidden_at"] = time.Now().UTC()
			values["hidden_reason"] = reason
		}
		affected, err := discussionThreadQuery(discussionID).
			WhereEq("id", threadID).
			Update(ctx, values)
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindThread, Target: threadID})
	})
}

func discussionReplyQuery(discussionID, threadID, commentID int64) *model.Builder[models.DiscussionComment] {
	return model.Related[models.DiscussionComment](&models.DiscussionThread{ID: threadID}, "comments").
		WhereEq("id", commentID).
		WhereHas("thread", func(q *model.Builder[models.DiscussionThread]) *model.Builder[models.DiscussionThread] {
			return q.WhereBelongsTo("discussion", &models.Discussion{ID: discussionID})
		})
}

// UpdateDiscussionReply replaces a reply body, stamping edited_at only when
// the text changed, with legacy optimistic-concurrency semantics.
func UpdateDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := discussionReplyQuery(discussionID, threadID, commentID).
			When(expectedVersion > 0, func(q *model.Builder[models.DiscussionComment]) *model.Builder[models.DiscussionComment] {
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
			exists, err := discussionReplyQuery(discussionID, threadID, commentID).Exists(ctx)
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
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindReply, Target: commentID, Parent: threadID})
	})
}

// DeleteDiscussionReply removes a reply when the discussion/thread/reply
// chain resolves.
func DeleteDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		affected, err := discussionReplyQuery(discussionID, threadID, commentID).Delete(ctx)
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindRemove, Target: commentID, Parent: threadID})
	})
}

// SetDiscussionReplyHidden minimizes a reply or restores it when reason is
// empty. Moderation does not bump the parent discussion's activity timestamp.
func SetDiscussionReplyHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	if reason != "" && !moderation.ValidHideReason(reason) {
		return ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		values := db.Values{"hidden_at": nil, "hidden_reason": nil}
		if reason != "" {
			values["hidden_at"] = time.Now().UTC()
			values["hidden_reason"] = reason
		}
		affected, err := discussionReplyQuery(discussionID, threadID, commentID).Update(ctx, values)
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindReply, Target: commentID, Parent: threadID})
	})
}
