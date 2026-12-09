package actions

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// CreateDiscussionThread appends an opening post, bumps the discussion's
// activity timestamp, and records the thread invalidation hint atomically.
func CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (*models.DiscussionThread, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.DiscussionThread, error) {
		discussion, err := model.Find[models.Discussion](ctx, discussionID)
		if db.IsNotFound(err) {
			return nil, sql.ErrNoRows
		}
		if err != nil {
			return nil, err
		}
		thread := &models.DiscussionThread{Body: body, AuthorID: nullableID(authorID)}
		if err := model.CreateRelated(ctx, &discussion, "threads", thread); err != nil {
			return nil, err
		}
		if _, err := model.Query[models.Discussion]().Where("id", "=", discussionID).Update(ctx, db.Values{"updated_at": thread.CreatedAt}); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindThread, Target: thread.ID}); err != nil {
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
			return nil, sql.ErrNoRows
		} else if err != nil {
			return nil, err
		}
		thread, err := model.Query[models.DiscussionThread]().
			Where("id", "=", threadID).
			Where("discussion_id", "=", discussionID).
			First(ctx)
		if db.IsNotFound(err) {
			return nil, ErrInvalidThread
		}
		if err != nil {
			return nil, err
		}

		reply := &models.DiscussionComment{Body: body, AuthorID: nullableID(authorID)}
		if err := model.CreateRelated(ctx, &thread, "comments", reply); err != nil {
			return nil, err
		}
		if _, err := model.Query[models.Discussion]().Where("id", "=", discussionID).Update(ctx, db.Values{"updated_at": reply.CreatedAt}); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindReply, Target: reply.ID, Parent: threadID}); err != nil {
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
			return sql.ErrNoRows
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
			return sql.ErrNoRows
		} else if err != nil {
			return err
		}
		if answer && category.Format != models.DiscussionFormatQA {
			return ErrNotAnswerable
		}

		var previous int64
		previous, err = model.Query[models.DiscussionThread]().
			Where("discussion_id", "=", discussionID).
			Where("is_answer", "=", true).
			Value[int64](ctx, "id")
		if db.IsNotFound(err) {
			previous = 0
		} else if err != nil {
			return err
		}

		if answer {
			if _, err := model.Query[models.DiscussionThread]().
				Where("discussion_id", "=", discussionID).
				Where("is_answer", "=", true).
				Update(ctx, db.Values{"is_answer": false}); err != nil {
				return err
			}
			if _, err := model.Query[models.DiscussionThread]().Where("id", "=", threadID).Update(ctx, db.Values{"is_answer": true}); err != nil {
				return err
			}
		} else if _, err := model.Query[models.DiscussionThread]().Where("id", "=", threadID).Update(ctx, db.Values{"is_answer": false}); err != nil {
			return err
		}
		if _, err := model.Query[models.Discussion]().Where("id", "=", discussionID).Update(ctx, db.Values{"updated_at": time.Now().UTC()}); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindAnswer, Target: threadID, Parent: previous}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindEdit, Target: discussionID})
	})
}
