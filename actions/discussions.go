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

func discussionCategory(ctx context.Context, id int64) (*models.DiscussionCategory, error) {
	category, err := model.Find[models.DiscussionCategory](ctx, id)
	if db.IsNotFound(err) {
		return nil, ErrInvalidCategory
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

// DiscussionInput carries validated form values for create/update. Positive
// ExpectedVersion makes update conditional.
type DiscussionInput struct {
	Title           string
	Body            string
	CategoryID      int64
	LabelIDs        []int64
	ExpectedVersion int64
}

// CreateDiscussion creates a discussion, replaces its valid label links, and
// records list/workspace-count invalidation hints atomically.
func CreateDiscussion(ctx context.Context, wsID int64, input DiscussionInput, authorID int64) (*models.Discussion, error) {
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.Discussion, error) {
		if _, err := discussionCategory(ctx, input.CategoryID); err != nil {
			return nil, err
		}
		discussion := &models.Discussion{
			WorkspaceID: wsID,
			CategoryID:  input.CategoryID,
			AuthorID:    nullableID(authorID),
			Title:       input.Title,
			Body:        input.Body,
		}
		if err := model.Create(ctx, discussion); err != nil {
			return nil, err
		}
		if err := replaceDiscussionLabels(ctx, discussion.ID, wsID, input.LabelIDs); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindNew, Target: discussion.ID}); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindEdit, Target: wsID}); err != nil {
			return nil, err
		}
		return discussion, nil
	})
}

// UpdateDiscussion replaces mutable fields and labels with legacy optimistic-
// concurrency semantics. Moving away from a qa category clears stranded
// answer marks and emits the resync hint in the same transaction.
func UpdateDiscussion(ctx context.Context, id int64, input DiscussionInput) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		category, err := discussionCategory(ctx, input.CategoryID)
		if err != nil {
			return err
		}
		query := db.Table("discussions").Where("id", "=", id)
		if input.ExpectedVersion > 0 {
			query = query.Where("version", "=", input.ExpectedVersion)
		}
		affected, err := query.Update(ctx, db.Values{
			"title":       input.Title,
			"body":        input.Body,
			"category_id": input.CategoryID,
			"version":     db.Raw("version + 1"),
			"updated_at":  time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := db.Table("discussions").Where("id", "=", id).Count(ctx)
			if err != nil {
				return err
			}
			if exists == 0 {
				return sql.ErrNoRows
			}
			if input.ExpectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}

		discussion, err := model.Find[models.Discussion](ctx, id)
		if err != nil {
			return err
		}
		if err := replaceDiscussionLabels(ctx, discussion.ID, discussion.WorkspaceID, input.LabelIDs); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussion.ID), Kind: liveupdates.KindEdit, Target: discussion.ID}); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindEdit, Target: discussion.ID}); err != nil {
			return err
		}
		if category.Format != models.DiscussionFormatQA {
			cleared, err := db.Table("discussion_threads").
				Where("discussion_id", "=", discussion.ID).
				Where("is_answer", "=", true).
				Update(ctx, db.Values{"is_answer": false})
			if err != nil {
				return err
			}
			if cleared > 0 {
				if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussion.ID), Kind: liveupdates.KindResync, Target: discussion.ID}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// DeleteDiscussion removes a discussion and records detail/list/workspace-
// count invalidation hints in the same transaction. Threads and replies are
// removed by the schema's cascades.
func DeleteDiscussion(ctx context.Context, id int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		discussion, err := model.Find[models.Discussion](ctx, id)
		if db.IsNotFound(err) {
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &discussion); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussion.ID), Kind: liveupdates.KindDelete, Target: discussion.ID}); err != nil {
			return err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindDelete, Target: discussion.ID}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindEdit, Target: discussion.WorkspaceID})
	})
}

// replaceDiscussionLabels keeps the legacy quiet-filtering contract: missing,
// archived, wrong-kind, or out-of-scope label ids are simply not linked.
func replaceDiscussionLabels(ctx context.Context, discussionID, wsID int64, labelIDs []int64) error {
	if _, err := db.Exec(ctx,
		"DELETE FROM discussion_labels WHERE discussion_id = ? AND label_id NOT IN (SELECT id FROM labels WHERE archived = 1)",
		discussionID); err != nil {
		return err
	}
	for _, labelID := range labelIDs {
		if _, err := db.Exec(ctx,
			`INSERT OR IGNORE INTO discussion_labels(discussion_id, label_id)
				SELECT ?, id FROM labels WHERE id = ? AND kind = 'discussion' AND archived = 0
				AND (workspace_id IS NULL OR workspace_id = ?)`,
			discussionID, labelID, wsID); err != nil {
			return err
		}
	}
	return nil
}
