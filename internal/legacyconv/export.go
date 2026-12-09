package legacyconv

import (
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/export"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// IssueMarkdown renders the frozen store-shaped issue export contract through
// the production model renderer.
func IssueMarkdown(issue *legacycontract.Issue, comments []*legacycontract.Comment, wsSlug string) string {
	return export.IssueMarkdown(issueModel(issue), commentModels(comments), wsSlug)
}

// DiscussionMarkdown renders the frozen store-shaped discussion export
// contract through the production model renderer.
func DiscussionMarkdown(discussion *legacycontract.Discussion, threads []*legacycontract.DiscussionThread, wsSlug string) string {
	return export.DiscussionMarkdown(discussionModel(discussion), threadModels(threads), wsSlug)
}

// PullRequestMarkdown renders the frozen store-shaped pull export contract
// through the production model renderer.
func PullRequestMarkdown(pr *store.PullRequest, commits []export.PRCommit, comments []*store.PRComment) string {
	return export.PullRequestMarkdown(export.PRMarkdownData{PR: pullModel(pr), Commits: commits, Comments: pullCommentModels(comments)})
}

func userModel(user *legacycontract.User) *models.User {
	if user == nil {
		return nil
	}
	return &models.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func labelModels(labels []legacycontract.Label) []models.Label {
	out := make([]models.Label, 0, len(labels))
	for _, label := range labels {
		var workspaceID *int64
		if label.WorkspaceID != 0 {
			id := label.WorkspaceID
			workspaceID = &id
		}
		out = append(out, models.Label{
			ID:          label.ID,
			WorkspaceID: workspaceID,
			Kind:        label.Kind,
			Name:        label.Name,
			Color:       label.Color,
			Version:     label.Version,
			Archived:    label.Archived,
		})
	}
	return out
}

func moderationModel(m legacycontract.Moderation) (editedAt, hiddenAt *time.Time, hiddenReason *string) {
	if m.Edited() {
		edited := m.EditedAt
		editedAt = &edited
	}
	if m.Hidden {
		hidden := time.Time{}
		hiddenAt = &hidden
	}
	if m.HiddenReason != "" {
		reason := m.HiddenReason
		hiddenReason = &reason
	}
	return editedAt, hiddenAt, hiddenReason
}

func issueModel(issue *legacycontract.Issue) *models.Issue {
	if issue == nil {
		return nil
	}
	return &models.Issue{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
		Title:       issue.Title,
		Body:        issue.Body,
		Status:      issue.Status,
		Version:     issue.Version,
		CreatedAt:   issue.CreatedAt,
		UpdatedAt:   issue.UpdatedAt,
		Author:      userModel(issue.Author),
		Labels:      labelModels(issue.Labels),
	}
}

func commentModel(comment *legacycontract.Comment) *models.Comment {
	if comment == nil {
		return nil
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
	return &models.Comment{
		ID:           comment.ID,
		IssueID:      comment.IssueID,
		Body:         comment.Body,
		Version:      comment.Version,
		CreatedAt:    comment.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(comment.Author),
	}
}

func commentModels(comments []*legacycontract.Comment) []*models.Comment {
	out := make([]*models.Comment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, commentModel(comment))
	}
	return out
}

func discussionModel(discussion *legacycontract.Discussion) *models.Discussion {
	if discussion == nil {
		return nil
	}
	return &models.Discussion{
		ID:          discussion.ID,
		WorkspaceID: discussion.WorkspaceID,
		CategoryID:  discussion.Category.ID,
		Title:       discussion.Title,
		Body:        discussion.Body,
		Version:     discussion.Version,
		CreatedAt:   discussion.CreatedAt,
		UpdatedAt:   discussion.UpdatedAt,
		Category: &models.DiscussionCategory{
			ID:          discussion.Category.ID,
			Name:        discussion.Category.Name,
			Slug:        discussion.Category.Slug,
			Description: discussion.Category.Description,
			Format:      discussion.Category.Format,
		},
		Author:   userModel(discussion.Author),
		Answered: discussion.Answered,
		Labels:   labelModels(discussion.Labels),
	}
}

func threadModel(thread *legacycontract.DiscussionThread) models.DiscussionThread {
	if thread == nil {
		return models.DiscussionThread{}
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(thread.Moderation)
	out := models.DiscussionThread{
		ID:           thread.ID,
		DiscussionID: thread.DiscussionID,
		IsAnswer:     thread.IsAnswer,
		Body:         thread.Body,
		Version:      thread.Version,
		CreatedAt:    thread.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(thread.Author),
	}
	for _, comment := range thread.Comments {
		if comment == nil {
			continue
		}
		editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
		out.Comments = append(out.Comments, models.DiscussionComment{
			ID:           comment.ID,
			ThreadID:     comment.ThreadID,
			Body:         comment.Body,
			Version:      comment.Version,
			CreatedAt:    comment.CreatedAt,
			EditedAt:     editedAt,
			HiddenAt:     hiddenAt,
			HiddenReason: hiddenReason,
			Author:       userModel(comment.Author),
		})
	}
	return out
}

func threadModels(threads []*legacycontract.DiscussionThread) []models.DiscussionThread {
	out := make([]models.DiscussionThread, 0, len(threads))
	for _, thread := range threads {
		out = append(out, threadModel(thread))
	}
	return out
}

func pullModel(pr *store.PullRequest) *models.PullRequest {
	if pr == nil {
		return nil
	}
	nullable := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	return &models.PullRequest{
		ID:           pr.ID,
		BaseRef:      pr.BaseRef,
		HeadRef:      pr.HeadRef,
		Title:        pr.Title,
		Body:         pr.Body,
		Status:       pr.Status,
		Author:       userModel(pr.Author),
		BaseSHA:      nullable(pr.BaseSHA),
		HeadSHA:      nullable(pr.HeadSHA),
		MergeBaseSHA: nullable(pr.MergeBaseSHA),
		MergeSHA:     nullable(pr.MergeSHA),
		MergeMethod:  nullable(pr.MergeMethod),
		CreatedAt:    pr.CreatedAt,
		Version:      pr.Version,
		UpdatedAt:    pr.UpdatedAt,
		ClosedAt:     pr.ClosedAt,
	}
}

func pullCommentModel(comment *store.PRComment) *models.PullComment {
	if comment == nil {
		return nil
	}
	nullable := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
	out := &models.PullComment{
		ID:           comment.ID,
		PRID:         comment.PRID,
		Side:         comment.Side,
		Body:         comment.Body,
		Version:      comment.Version,
		CreatedAt:    comment.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(comment.Author),
	}
	if comment.Path != "" {
		out.Path = nullable(comment.Path)
		line := int64(comment.Line)
		out.Line = &line
		out.AnchorSHA = nullable(comment.AnchorSHA)
		out.DiffSnippet = nullable(comment.DiffSnippet)
	}
	return out
}

func pullCommentModels(comments []*store.PRComment) []*models.PullComment {
	out := make([]*models.PullComment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, pullCommentModel(comment))
	}
	return out
}
