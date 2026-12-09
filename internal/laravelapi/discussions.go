package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
)

// Discussions adapts production discussion/thread/reply actions and read
// models to the frozen /api/v1 backend shape.
type Discussions struct {
	database *db.DB
}

func NewDiscussions(database *db.DB) *Discussions {
	return &Discussions{database: database}
}

func (s *Discussions) ListDiscussions(ctx context.Context, wsID int64, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error) {
	discussions, total, err := discussionload.ListDiscussions(s.database.Context(ctx), wsID, legacyconv.DiscussionFilter(f))
	return legacyconv.Discussions(discussions), total, err
}

func (s *Discussions) GetDiscussionInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Discussion, error) {
	discussion, err := discussionload.DiscussionInWorkspace(s.database.Context(ctx), wsID, id)
	return legacyconv.Discussion(discussion), err
}

func (s *Discussions) GetDiscussionDetailInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Discussion, []*legacycontract.DiscussionThread, error) {
	discussion, threads, err := discussionload.DetailInWorkspace(s.database.Context(ctx), wsID, id)
	return legacyconv.Discussion(discussion), legacyconv.DiscussionThreads(threads), err
}

func (s *Discussions) ListDiscussionCategories(ctx context.Context) ([]*legacycontract.DiscussionCategory, error) {
	categories, err := discussionload.ListCategories(s.database.Context(ctx))
	return legacyconv.DiscussionCategories(categories), err
}

func (s *Discussions) GetDiscussionThread(ctx context.Context, discussionID, threadID int64) (*legacycontract.DiscussionThread, error) {
	thread, err := discussionload.ThreadInDiscussion(s.database.Context(ctx), discussionID, threadID)
	return legacyconv.DiscussionThread(thread), err
}

func (s *Discussions) GetDiscussionReply(ctx context.Context, discussionID, threadID, commentID int64) (*legacycontract.DiscussionComment, error) {
	reply, err := discussionload.ReplyInThread(s.database.Context(ctx), discussionID, threadID, commentID)
	return legacyconv.DiscussionComment(reply), err
}

func (s *Discussions) CreateDiscussion(ctx context.Context, wsID int64, input legacycontract.DiscussionInput, authorID int64) (int64, error) {
	discussion, err := actions.CreateDiscussion(s.database.Context(ctx), wsID, legacyconv.DiscussionInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return discussion.ID, nil
}

func (s *Discussions) UpdateDiscussion(ctx context.Context, id int64, input legacycontract.DiscussionInput) error {
	return actions.UpdateDiscussion(s.database.Context(ctx), id, legacyconv.DiscussionInput(input))
}

func (s *Discussions) DeleteDiscussion(ctx context.Context, id int64) error {
	return actions.DeleteDiscussion(s.database.Context(ctx), id)
}

func (s *Discussions) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	thread, err := actions.CreateDiscussionThread(s.database.Context(ctx), discussionID, body, authorID)
	if err != nil {
		return 0, err
	}
	return thread.ID, nil
}

func (s *Discussions) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	reply, err := actions.CreateDiscussionReply(s.database.Context(ctx), discussionID, threadID, body, authorID)
	if err != nil {
		return 0, err
	}
	return reply.ID, nil
}

func (s *Discussions) SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	return actions.SetThreadAnswer(s.database.Context(ctx), discussionID, threadID, answer)
}

func (s *Discussions) UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	return actions.UpdateDiscussionThread(s.database.Context(ctx), discussionID, threadID, body, expectedVersion)
}

func (s *Discussions) DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	return actions.DeleteDiscussionThread(s.database.Context(ctx), discussionID, threadID)
}

func (s *Discussions) SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	return actions.SetDiscussionThreadHidden(s.database.Context(ctx), discussionID, threadID, reason)
}

func (s *Discussions) UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	return actions.UpdateDiscussionReply(s.database.Context(ctx), discussionID, threadID, commentID, body, expectedVersion)
}

func (s *Discussions) DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error {
	return actions.DeleteDiscussionReply(s.database.Context(ctx), discussionID, threadID, commentID)
}

func (s *Discussions) SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	return actions.SetDiscussionReplyHidden(s.database.Context(ctx), discussionID, threadID, commentID, reason)
}
