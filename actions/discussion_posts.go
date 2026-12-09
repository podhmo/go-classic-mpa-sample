package actions

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// CreateDiscussionThread appends an opening post, bumps the discussion's
// activity timestamp, and records the thread invalidation hint atomically.
func CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (*models.DiscussionThread, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.DiscussionThread, error) {
		if _, err := model.Find[models.Discussion](ctx, discussionID); db.IsNotFound(err) {
			return nil, store.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		thread := &models.DiscussionThread{DiscussionID: discussionID, Body: body, AuthorID: nullableID(authorID)}
		if err := model.Create(ctx, thread); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "UPDATE discussions SET updated_at = ? WHERE id = ?", thread.CreatedAt, discussionID); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindThread, Target: thread.ID}); err != nil {
			return nil, err
		}
		return thread, nil
	})
}

// CreateDiscussionReply appends a reply to a thread of the discussion and
// records the reply hint with its thread as parent.
func CreateDiscussionReply(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (*models.DiscussionComment, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.DiscussionComment, error) {
		if _, err := model.Find[models.Discussion](ctx, discussionID); db.IsNotFound(err) {
			return nil, store.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		if _, err := model.Query[models.DiscussionThread]().
			Where("id", "=", threadID).
			Where("discussion_id", "=", discussionID).
			First(ctx); db.IsNotFound(err) {
			return nil, store.ErrInvalidThread
		} else if err != nil {
			return nil, err
		}

		reply := &models.DiscussionComment{ThreadID: threadID, Body: body, AuthorID: nullableID(authorID)}
		if err := model.Create(ctx, reply); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "UPDATE discussions SET updated_at = ? WHERE id = ?", reply.CreatedAt, discussionID); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindReply, Target: reply.ID, Parent: threadID}); err != nil {
			return nil, err
		}
		return reply, nil
	})
}

// SetThreadAnswer marks or unmarks a thread as the answer. Marking a second
// thread moves the mark; the change's parent carries the previous holder so
// clients can re-render both rows.
func SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		discussion, err := model.Query[models.Discussion]().Where("id", "=", discussionID).First(ctx)
		if db.IsNotFound(err) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		category, err := model.Find[models.DiscussionCategory](ctx, discussion.CategoryID)
		if err != nil {
			return err
		}
		if _, err := model.Query[models.DiscussionThread]().
			Where("id", "=", threadID).
			Where("discussion_id", "=", discussionID).
			First(ctx); db.IsNotFound(err) {
			return store.ErrNotFound
		} else if err != nil {
			return err
		}
		if answer && category.Format != store.CategoryFormatQA {
			return store.ErrNotAnswerable
		}

		var previous int64
		previous, err = db.SelectOne[int64](ctx,
			"SELECT id FROM discussion_threads WHERE discussion_id = ? AND is_answer = 1",
			discussionID)
		if db.IsNotFound(err) {
			previous = 0
		} else if err != nil {
			return err
		}

		if answer {
			if _, err := db.Exec(ctx,
				"UPDATE discussion_threads SET is_answer = 0 WHERE discussion_id = ? AND is_answer = 1",
				discussionID); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, "UPDATE discussion_threads SET is_answer = 1 WHERE id = ?", threadID); err != nil {
				return err
			}
		} else if _, err := db.Exec(ctx, "UPDATE discussion_threads SET is_answer = 0 WHERE id = ?", threadID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "UPDATE discussions SET updated_at = ? WHERE id = ?", time.Now().UTC(), discussionID); err != nil {
			return err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindAnswer, Target: threadID, Parent: previous}); err != nil {
			return err
		}
		return RecordChange(ctx, events.Change{Topic: events.DiscussionsTopic, Kind: events.KindEdit, Target: discussionID})
	})
}
