package actions

import (
	"context"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// replaceLabelLinks keeps the legacy quiet-filtering contract: missing,
// archived, wrong-kind, or out-of-scope label ids are simply not linked.
// Links whose labels have since been archived are retained, while active
// links are replaced by the current valid input set.
func replaceLabelLinks[T any](ctx context.Context, owner *T, relation string, wsID int64, kind string, labelIDs []int64) error {
	linked, err := model.Related[models.Label](owner, relation).Get(ctx)
	if err != nil {
		return err
	}
	linkedIDs := make(map[int64]bool, len(linked))
	for _, label := range linked {
		linkedIDs[label.ID] = true
	}

	inputIDs := uniqueLabelIDs(labelIDs)
	var validIDs []int64
	if len(inputIDs) != 0 {
		validIDs, err = model.Query[models.Label]().
			WhereIn("id", inputIDs).
			Where("kind", "=", kind).
			Where("archived", "=", false).
			WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
				return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
			}).
			Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
	}
	valid := make(map[int64]bool, len(validIDs))
	for _, labelID := range validIDs {
		valid[labelID] = true
	}

	var detachIDs []int64
	for _, label := range linked {
		if label.Archived || valid[label.ID] {
			continue
		}
		detachIDs = append(detachIDs, label.ID)
	}
	if len(detachIDs) != 0 {
		if _, err := model.Detach(ctx, owner, relation, detachIDs...); err != nil {
			return err
		}
	}

	var attachIDs []int64
	for _, labelID := range validIDs {
		if !linkedIDs[labelID] {
			attachIDs = append(attachIDs, labelID)
		}
	}
	if len(attachIDs) == 0 {
		return nil
	}
	return model.Attach(ctx, owner, relation, attachIDs...)
}

func replaceIssueLabelLinks(ctx context.Context, issueID, wsID int64, labelIDs []int64) error {
	return replaceLabelLinks(ctx, &models.Issue{ID: issueID}, "labels", wsID, models.LabelKindIssue, labelIDs)
}

func replaceDiscussionLabelLinks(ctx context.Context, discussionID, wsID int64, labelIDs []int64) error {
	return replaceLabelLinks(ctx, &models.Discussion{ID: discussionID}, "labels", wsID, models.LabelKindDiscussion, labelIDs)
}

func uniqueLabelIDs(labelIDs []int64) []int64 {
	seen := make(map[int64]bool, len(labelIDs))
	out := make([]int64, 0, len(labelIDs))
	for _, labelID := range labelIDs {
		if seen[labelID] {
			continue
		}
		seen[labelID] = true
		out = append(out, labelID)
	}
	return out
}
