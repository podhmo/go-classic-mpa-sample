package legacyconv

import (
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Pull converts a production pull model to the frozen legacy DTO used by the
// API/CLI/classic compatibility boundary.
func Pull(pull *models.PullRequest) *legacycontract.PullRequest {
	if pull == nil {
		return nil
	}
	return &legacycontract.PullRequest{
		ID:           pull.ID,
		BaseRef:      pull.BaseRef,
		HeadRef:      pull.HeadRef,
		Title:        pull.Title,
		Body:         pull.Body,
		Status:       pull.Status,
		Author:       User(pull.Author),
		BaseSHA:      pull.BaseSHAValue(),
		HeadSHA:      pull.HeadSHAValue(),
		MergeBaseSHA: pull.MergeBaseSHAValue(),
		MergeSHA:     pull.MergeSHAValue(),
		MergeMethod:  pull.MergeMethodValue(),
		CreatedAt:    pull.CreatedAt,
		Version:      pull.Version,
		UpdatedAt:    pull.UpdatedAt,
		ClosedAt:     pull.ClosedAt,
	}
}

func Pulls(pulls []*models.PullRequest) []*legacycontract.PullRequest {
	out := make([]*legacycontract.PullRequest, 0, len(pulls))
	for _, pull := range pulls {
		out = append(out, Pull(pull))
	}
	return out
}

// PullComment converts a production pull comment model to the frozen legacy
// DTO. Nullable anchor/path/line fields collapse to the legacy zero anchor.
func PullComment(comment *models.PullComment) *legacycontract.PRComment {
	if comment == nil {
		return nil
	}
	return &legacycontract.PRComment{
		ID:          comment.ID,
		PRID:        comment.PRID,
		Path:        comment.PathValue(),
		Line:        comment.LineValue(),
		Side:        comment.Side,
		AnchorSHA:   comment.AnchorSHAValue(),
		DiffSnippet: comment.DiffSnippetValue(),
		Body:        comment.Body,
		Version:     comment.Version,
		CreatedAt:   comment.CreatedAt,
		Author:      User(comment.Author),
		Moderation:  moderation(comment.EditedAt, comment.HiddenAt, comment.HiddenReason),
	}
}

func PullComments(comments []*models.PullComment) []*legacycontract.PRComment {
	out := make([]*legacycontract.PRComment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, PullComment(comment))
	}
	return out
}
