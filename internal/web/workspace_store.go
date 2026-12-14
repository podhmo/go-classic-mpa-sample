//declscope:shared

package web

import (
	"context"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// WorkspaceStore is the workspace-bound persistence contract used by
// /w/{slug} resource handlers. The workspace is part of the value, so
// callers do not pass wsID around or repeat membership checks.
type WorkspaceStore interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error

	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
	ListArchivedLabels(ctx context.Context, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	CreateLabel(ctx context.Context, kind string, in store.LabelInput, master bool) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error

	ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error)
	CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error)
	CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error)
	SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error
	UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error
	DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error
	SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error
	UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error
	DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error
	SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error
}

// WorkspaceStoreFactory builds the workspace-bound store for an already
// resolved workspace. The composition root owns the binding; handlers only
// see the scoped contract.
type WorkspaceStoreFactory func(ws *store.Workspace) WorkspaceStore

func workspaceStoreAdapterFactory(st Store) WorkspaceStoreFactory {
	return func(ws *store.Workspace) WorkspaceStore {
		return workspaceStoreAdapter{Store: st, wsID: ws.ID}
	}
}

// workspaceStoreAdapter adapts the legacy unscoped Store shape to
// WorkspaceStore. It exists for in-memory web fixtures; production wiring
// passes store.ScopedStore through the New constructor factory.
type workspaceStoreAdapter struct {
	Store
	wsID int64
}

func (a workspaceStoreAdapter) ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error) {
	return a.Store.ListIssues(ctx, a.wsID, f)
}

func (a workspaceStoreAdapter) GetIssue(ctx context.Context, id int64) (*store.Issue, error) {
	i, err := a.Store.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	if i.WorkspaceID != a.wsID {
		return nil, &store.WorkspaceMismatchError{WorkspaceID: i.WorkspaceID}
	}
	return i, nil
}

func (a workspaceStoreAdapter) CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error) {
	return a.Store.CreateIssue(ctx, a.wsID, in, authorID)
}

func (a workspaceStoreAdapter) requireIssue(ctx context.Context, id int64) error {
	_, err := a.GetIssue(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.Store.UpdateIssue(ctx, id, in)
}

func (a workspaceStoreAdapter) SetIssueStatus(ctx context.Context, id int64, status string) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.Store.SetIssueStatus(ctx, id, status)
}

func (a workspaceStoreAdapter) DeleteIssue(ctx context.Context, id int64) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.Store.DeleteIssue(ctx, id)
}

func (a workspaceStoreAdapter) ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error) {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return nil, err
	}
	return a.Store.ListComments(ctx, issueID)
}

func (a workspaceStoreAdapter) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return 0, err
	}
	return a.Store.CreateComment(ctx, issueID, body, authorID)
}

func (a workspaceStoreAdapter) UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.Store.UpdateCommentVersion(ctx, issueID, commentID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteComment(ctx context.Context, issueID, commentID int64) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.Store.DeleteComment(ctx, issueID, commentID)
}

func (a workspaceStoreAdapter) SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.Store.SetCommentHidden(ctx, issueID, commentID, reason)
}

func (a workspaceStoreAdapter) ListLabels(ctx context.Context, kind string) ([]*store.Label, error) {
	return a.Store.ListLabels(ctx, a.wsID, kind)
}

func (a workspaceStoreAdapter) ListArchivedLabels(ctx context.Context, kind string) ([]*store.Label, error) {
	return a.Store.ListArchivedLabels(ctx, a.wsID, kind)
}

func (a workspaceStoreAdapter) GetLabel(ctx context.Context, id int64) (*store.Label, error) {
	l, err := a.Store.GetLabel(ctx, id)
	if err != nil {
		return nil, err
	}
	if l.WorkspaceID != 0 && l.WorkspaceID != a.wsID {
		return nil, &store.WorkspaceMismatchError{WorkspaceID: l.WorkspaceID}
	}
	return l, nil
}

func (a workspaceStoreAdapter) CreateLabel(ctx context.Context, kind string, in store.LabelInput, master bool) (int64, error) {
	wsID := a.wsID
	if master {
		wsID = 0
	}
	return a.Store.CreateLabel(ctx, wsID, kind, in)
}

func (a workspaceStoreAdapter) requireLabel(ctx context.Context, id int64) error {
	_, err := a.GetLabel(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error {
	if err := a.requireLabel(ctx, id); err != nil {
		return err
	}
	return a.Store.UpdateLabel(ctx, id, in)
}

func (a workspaceStoreAdapter) ArchiveLabel(ctx context.Context, id int64, archived bool) error {
	if err := a.requireLabel(ctx, id); err != nil {
		return err
	}
	return a.Store.ArchiveLabel(ctx, id, archived)
}

func (a workspaceStoreAdapter) ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error) {
	return a.Store.ListDiscussions(ctx, a.wsID, f)
}

func (a workspaceStoreAdapter) GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error) {
	d, err := a.Store.GetDiscussion(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.WorkspaceID != a.wsID {
		return nil, &store.WorkspaceMismatchError{WorkspaceID: d.WorkspaceID}
	}
	return d, nil
}

func (a workspaceStoreAdapter) CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error) {
	return a.Store.CreateDiscussion(ctx, a.wsID, in, authorID)
}

func (a workspaceStoreAdapter) requireDiscussion(ctx context.Context, id int64) error {
	_, err := a.GetDiscussion(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error {
	if err := a.requireDiscussion(ctx, id); err != nil {
		return err
	}
	return a.Store.UpdateDiscussion(ctx, id, in)
}

func (a workspaceStoreAdapter) DeleteDiscussion(ctx context.Context, id int64) error {
	if err := a.requireDiscussion(ctx, id); err != nil {
		return err
	}
	return a.Store.DeleteDiscussion(ctx, id)
}

func (a workspaceStoreAdapter) ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return nil, err
	}
	return a.Store.ListDiscussionThreads(ctx, discussionID)
}

func (a workspaceStoreAdapter) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	return a.Store.CreateDiscussionThread(ctx, discussionID, body, authorID)
}

func (a workspaceStoreAdapter) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	return a.Store.CreateDiscussionComment(ctx, discussionID, threadID, body, authorID)
}

func (a workspaceStoreAdapter) SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.SetThreadAnswer(ctx, discussionID, threadID, answer)
}

func (a workspaceStoreAdapter) UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.UpdateDiscussionThreadVersion(ctx, discussionID, threadID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.DeleteDiscussionThread(ctx, discussionID, threadID)
}

func (a workspaceStoreAdapter) SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.SetDiscussionThreadHidden(ctx, discussionID, threadID, reason)
}

func (a workspaceStoreAdapter) UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.UpdateDiscussionCommentVersion(ctx, discussionID, threadID, commentID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.DeleteDiscussionComment(ctx, discussionID, threadID, commentID)
}

func (a workspaceStoreAdapter) SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.Store.SetDiscussionCommentHidden(ctx, discussionID, threadID, commentID, reason)
}
