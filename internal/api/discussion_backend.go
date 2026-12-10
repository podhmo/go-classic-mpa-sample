package api

import (
	"context"

	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
)

// classicDiscussionBackend adapts the frozen store contract to the narrow
// discussion backend shape. Unlike workspaces, issues, and labels, discussion
// detail/thread lookup needs composition beyond single store methods, so the
// classic side gets this small adapter instead of leaking those branches into
// request handlers.
type classicDiscussionBackend struct {
	store ClassicStore
}

func (b classicDiscussionBackend) ListDiscussions(ctx context.Context, wsID int64, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error) {
	return b.store.ListDiscussions(ctx, wsID, f)
}

func (b classicDiscussionBackend) GetDiscussionInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Discussion, error) {
	discussion, err := b.store.GetDiscussion(ctx, id)
	if err != nil {
		return nil, err
	}
	if discussion.WorkspaceID != wsID {
		return nil, legacycontract.ErrNotFound
	}
	return discussion, nil
}

func (b classicDiscussionBackend) GetDiscussionDetailInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Discussion, []*legacycontract.DiscussionThread, error) {
	discussion, err := b.GetDiscussionInWorkspace(ctx, wsID, id)
	if err != nil {
		return nil, nil, err
	}
	threads, err := b.store.ListDiscussionThreads(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return discussion, threads, nil
}

func (b classicDiscussionBackend) ListDiscussionCategories(ctx context.Context) ([]*legacycontract.DiscussionCategory, error) {
	return b.store.ListDiscussionCategories(ctx)
}

func (b classicDiscussionBackend) GetDiscussionThread(ctx context.Context, discussionID, threadID int64) (*legacycontract.DiscussionThread, error) {
	threads, err := b.store.ListDiscussionThreads(ctx, discussionID)
	if err != nil {
		return nil, err
	}
	for _, thread := range threads {
		if thread.ID == threadID {
			return thread, nil
		}
	}
	return nil, legacycontract.ErrNotFound
}

func (b classicDiscussionBackend) GetDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64) (*legacycontract.DiscussionComment, error) {
	thread, err := b.GetDiscussionThread(ctx, discussionID, threadID)
	if err != nil {
		return nil, err
	}
	for _, comment := range thread.Comments {
		if comment.ID == commentID {
			return comment, nil
		}
	}
	return nil, legacycontract.ErrNotFound
}

func (b classicDiscussionBackend) CreateDiscussion(ctx context.Context, wsID int64, input legacycontract.DiscussionInput, authorID int64) (int64, error) {
	return b.store.CreateDiscussion(ctx, wsID, input, authorID)
}

func (b classicDiscussionBackend) UpdateDiscussion(ctx context.Context, id int64, input legacycontract.DiscussionInput) error {
	return b.store.UpdateDiscussion(ctx, id, input)
}

func (b classicDiscussionBackend) DeleteDiscussion(ctx context.Context, id int64) error {
	return b.store.DeleteDiscussion(ctx, id)
}

func (b classicDiscussionBackend) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	return b.store.CreateDiscussionThread(ctx, discussionID, body, authorID)
}

func (b classicDiscussionBackend) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	return b.store.CreateDiscussionComment(ctx, discussionID, threadID, body, authorID)
}

func (b classicDiscussionBackend) SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	return b.store.SetThreadAnswer(ctx, discussionID, threadID, answer)
}

func (b classicDiscussionBackend) UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	return b.store.UpdateDiscussionThreadVersion(ctx, discussionID, threadID, body, expectedVersion)
}

func (b classicDiscussionBackend) DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	return b.store.DeleteDiscussionThread(ctx, discussionID, threadID)
}

func (b classicDiscussionBackend) SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	return b.store.SetDiscussionThreadHidden(ctx, discussionID, threadID, reason)
}

func (b classicDiscussionBackend) UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	return b.store.UpdateDiscussionCommentVersion(ctx, discussionID, threadID, commentID, body, expectedVersion)
}

func (b classicDiscussionBackend) DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error {
	return b.store.DeleteDiscussionComment(ctx, discussionID, threadID, commentID)
}

func (b classicDiscussionBackend) SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	return b.store.SetDiscussionCommentHidden(ctx, discussionID, threadID, commentID, reason)
}
