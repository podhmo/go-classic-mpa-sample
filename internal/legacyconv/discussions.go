package legacyconv

import (
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

func moderation(editedAt, hiddenAt *time.Time, hiddenReason *string) legacycontract.Moderation {
	var out legacycontract.Moderation
	if editedAt != nil {
		out.EditedAt = *editedAt
	}
	out.Hidden = hiddenAt != nil
	if hiddenReason != nil {
		out.HiddenReason = *hiddenReason
	}
	return out
}

func DiscussionCategory(category *models.DiscussionCategory) store.DiscussionCategory {
	if category == nil {
		return store.DiscussionCategory{}
	}
	return store.DiscussionCategory{
		ID:          category.ID,
		Name:        category.Name,
		Slug:        category.Slug,
		Description: category.Description,
		Format:      category.Format,
	}
}

func Discussion(discussion *models.Discussion) *store.Discussion {
	if discussion == nil {
		return nil
	}
	out := &store.Discussion{
		ID:          discussion.ID,
		WorkspaceID: discussion.WorkspaceID,
		Title:       discussion.Title,
		Body:        discussion.Body,
		CreatedAt:   discussion.CreatedAt,
		Version:     discussion.Version,
		UpdatedAt:   discussion.UpdatedAt,
		Category:    DiscussionCategory(discussion.Category),
		Author:      User(discussion.Author),
		Answered:    discussion.Answered,
	}
	for _, label := range discussion.Labels {
		out.Labels = append(out.Labels, Label(label))
	}
	return out
}

func Discussions(discussions []*models.Discussion) []*store.Discussion {
	out := make([]*store.Discussion, 0, len(discussions))
	for _, discussion := range discussions {
		out = append(out, Discussion(discussion))
	}
	return out
}

func DiscussionCategories(categories []*models.DiscussionCategory) []*store.DiscussionCategory {
	out := make([]*store.DiscussionCategory, 0, len(categories))
	for _, category := range categories {
		converted := DiscussionCategory(category)
		out = append(out, &converted)
	}
	return out
}

func DiscussionThread(thread *models.DiscussionThread) *store.DiscussionThread {
	if thread == nil {
		return nil
	}
	out := &store.DiscussionThread{
		ID:           thread.ID,
		DiscussionID: thread.DiscussionID,
		IsAnswer:     thread.IsAnswer,
		Body:         thread.Body,
		Version:      thread.Version,
		CreatedAt:    thread.CreatedAt,
		Author:       User(thread.Author),
		Moderation:   moderation(thread.EditedAt, thread.HiddenAt, thread.HiddenReason),
	}
	for i := range thread.Comments {
		out.Comments = append(out.Comments, DiscussionComment(&thread.Comments[i]))
	}
	return out
}

func DiscussionThreads(threads []models.DiscussionThread) []*store.DiscussionThread {
	out := make([]*store.DiscussionThread, 0, len(threads))
	for i := range threads {
		out = append(out, DiscussionThread(&threads[i]))
	}
	return out
}

func DiscussionComment(comment *models.DiscussionComment) *store.DiscussionComment {
	if comment == nil {
		return nil
	}
	return &store.DiscussionComment{
		ID:         comment.ID,
		ThreadID:   comment.ThreadID,
		Body:       comment.Body,
		Version:    comment.Version,
		CreatedAt:  comment.CreatedAt,
		Author:     User(comment.Author),
		Moderation: moderation(comment.EditedAt, comment.HiddenAt, comment.HiddenReason),
	}
}
