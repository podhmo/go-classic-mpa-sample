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

// UpdateDiscussionThread replaces a thread body, stamping edited_at only when
// the text changed, with legacy optimistic-concurrency semantics.
func UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := db.Table("discussion_threads").Where("id", "=", threadID).Where("discussion_id", "=", discussionID)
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
			exists, err := db.Table("discussion_threads").Where("id", "=", threadID).Where("discussion_id", "=", discussionID).Count(ctx)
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
		return RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindThread, Target: threadID})
	})
}

// DeleteDiscussionThread removes a thread and its replies through the schema
// cascade. Deleting a marked answer also invalidates the discussion list.
func DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		thread, err := model.Query[models.DiscussionThread]().
			Where("id", "=", threadID).
			Where("discussion_id", "=", discussionID).
			First(ctx)
		if db.IsNotFound(err) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &thread); err != nil {
			return err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindRemove, Target: threadID}); err != nil {
			return err
		}
		if thread.IsAnswer {
			return RecordChange(ctx, events.Change{Topic: events.DiscussionsTopic, Kind: events.KindEdit, Target: discussionID})
		}
		return nil
	})
}

// SetDiscussionThreadHidden minimizes a thread or restores it when reason is
// empty. Replies stay visible because they are independent posts.
func SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	if reason != "" && !store.ValidHideReason(reason) {
		return store.ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		var result sql.Result
		var err error
		if reason == "" {
			result, err = db.Exec(ctx,
				"UPDATE discussion_threads SET hidden_at = NULL, hidden_reason = NULL WHERE id = ? AND discussion_id = ?",
				threadID, discussionID)
		} else {
			result, err = db.Exec(ctx,
				"UPDATE discussion_threads SET hidden_at = ?, hidden_reason = ? WHERE id = ? AND discussion_id = ?",
				time.Now().UTC(), reason, threadID, discussionID)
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
		return RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindThread, Target: threadID})
	})
}

const discussionReplyChainExists = `EXISTS (
	SELECT 1 FROM discussion_threads t
	WHERE t.id = discussion_comments.thread_id AND t.discussion_id = ?)`

func discussionReplyQuery(discussionID, threadID, commentID int64) *db.Query {
	return db.Table("discussion_comments").
		Where("id", "=", commentID).
		Where("thread_id", "=", threadID).
		WhereRaw(discussionReplyChainExists, discussionID)
}

// UpdateDiscussionReply replaces a reply body, stamping edited_at only when
// the text changed, with legacy optimistic-concurrency semantics.
func UpdateDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := discussionReplyQuery(discussionID, threadID, commentID)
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
			exists, err := discussionReplyQuery(discussionID, threadID, commentID).Count(ctx)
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
		return RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindReply, Target: commentID, Parent: threadID})
	})
}

// DeleteDiscussionReply removes a reply when the discussion/thread/reply
// chain resolves.
func DeleteDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		result, err := db.Exec(ctx,
			`DELETE FROM discussion_comments
				WHERE id = ? AND thread_id = ? AND `+discussionReplyChainExists,
			commentID, threadID, discussionID)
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
		return RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindRemove, Target: commentID, Parent: threadID})
	})
}

// SetDiscussionReplyHidden minimizes a reply or restores it when reason is
// empty. Moderation does not bump the parent discussion's activity timestamp.
func SetDiscussionReplyHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	if reason != "" && !store.ValidHideReason(reason) {
		return store.ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		var result sql.Result
		var err error
		if reason == "" {
			result, err = db.Exec(ctx,
				`UPDATE discussion_comments SET hidden_at = NULL, hidden_reason = NULL
					WHERE id = ? AND thread_id = ? AND `+discussionReplyChainExists,
				commentID, threadID, discussionID)
		} else {
			result, err = db.Exec(ctx,
				`UPDATE discussion_comments SET hidden_at = ?, hidden_reason = ?
					WHERE id = ? AND thread_id = ? AND `+discussionReplyChainExists,
				time.Now().UTC(), reason, commentID, threadID, discussionID)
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
		return RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindReply, Target: commentID, Parent: threadID})
	})
}
