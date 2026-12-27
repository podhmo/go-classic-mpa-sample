//declscope:shared

package web

import (
	"context"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// issueGetter is the minimal parent lookup shared by detail and moderation
// helpers.
type issueGetter interface {
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
}

// discussionGetter is the minimal parent lookup shared by detail and
// moderation helpers.
type discussionGetter interface {
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
}

// issueStore is the workspace-scoped issue resource contract.
type issueStore interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
}

// issueCommentStore is the workspace-scoped issue-comment resource contract.
type issueCommentStore interface {
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
}

// labelCatalog is the read-only label picker/filter capability issue and
// discussion pages need.
type labelCatalog interface {
	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
}

// labelStore is the workspace-scoped label administration contract.
type labelStore interface {
	labelCatalog
	ListArchivedLabels(ctx context.Context, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	CreateLabel(ctx context.Context, kind string, in store.LabelInput, master bool) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
}

// discussionStore is the workspace-scoped discussion resource contract.
type discussionStore interface {
	ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
}

// discussionThreadStore is the workspace-scoped thread/reply contract.
type discussionThreadStore interface {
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

// issueWorkspaceStore is the role contract used by issue pages: issues,
// their comments, and the label catalog their list/forms render.
type issueWorkspaceStore interface {
	issueStore
	issueCommentStore
	labelCatalog
}

// issueCommentWorkspaceStore is the role contract used by issue-comment
// moderation: the parent issue is needed for canonical redirects and render
// state, while writes stay confined to the comment resource.
type issueCommentWorkspaceStore interface {
	issueGetter
	issueCommentStore
}

// issueDetailStore is the read role used by live-update fragments.
type issueDetailStore interface {
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
}

// discussionWorkspaceStore is the role contract used by discussion pages:
// discussions, their threads/replies, and the label catalog forms render.
type discussionWorkspaceStore interface {
	discussionStore
	discussionThreadStore
	labelCatalog
}

// discussionThreadWorkspaceStore is the role contract used by thread/reply
// moderation: the parent discussion is needed for canonical redirects and
// render state, while writes stay confined to the thread/reply resource.
type discussionThreadWorkspaceStore interface {
	discussionGetter
	discussionThreadStore
}

// discussionDetailStore is the read role used by live-update fragments.
type discussionDetailStore interface {
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error)
}

// WorkspaceStore is the complete scoped product the composition root must be
// able to build. Route handlers depend on the smaller resource/role contracts
// above; this composite exists only so one factory can carry the scoped
// implementation through routing before it is narrowed.
type WorkspaceStore interface {
	issueStore
	issueCommentStore
	labelStore
	discussionStore
	discussionThreadStore
}

// Route role contracts must remain structural subsets of WorkspaceStore:
// scoped narrows the complete product with a type assertion after inference.
var (
	_ issueWorkspaceStore            = WorkspaceStore(nil)
	_ issueCommentWorkspaceStore     = WorkspaceStore(nil)
	_ issueDetailStore               = WorkspaceStore(nil)
	_ labelStore                     = WorkspaceStore(nil)
	_ discussionWorkspaceStore       = WorkspaceStore(nil)
	_ discussionThreadWorkspaceStore = WorkspaceStore(nil)
	_ discussionDetailStore          = WorkspaceStore(nil)
)

// unscopedWorkspaceStore is the legacy fixture shape adapted by
// workspaceStoreAdapter. It is deliberately unexported: production handlers
// must depend on the scoped contracts above, not on wsID-passing persistence.
type unscopedWorkspaceStore interface {
	ListIssues(ctx context.Context, wsID int64, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, wsID int64, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	ListArchivedLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	CreateLabel(ctx context.Context, wsID int64, kind string, in store.LabelInput) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
	ListDiscussions(ctx context.Context, wsID int64, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, wsID int64, in store.DiscussionInput, authorID int64) (int64, error)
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

func workspaceStoreAdapterFactory(st unscopedWorkspaceStore) WorkspaceStoreFactory {
	return func(ws *store.Workspace) WorkspaceStore {
		return workspaceStoreAdapter{unscopedWorkspaceStore: st, wsID: ws.ID}
	}
}

// workspaceStoreAdapter adapts the legacy unscoped fixture shape to
// WorkspaceStore. It exists for in-memory web fixtures; production wiring
// passes store.ScopedStore through the New constructor factory.
type workspaceStoreAdapter struct {
	unscopedWorkspaceStore
	wsID int64
}

func (a workspaceStoreAdapter) ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error) {
	return a.unscopedWorkspaceStore.ListIssues(ctx, a.wsID, f)
}

func (a workspaceStoreAdapter) GetIssue(ctx context.Context, id int64) (*store.Issue, error) {
	i, err := a.unscopedWorkspaceStore.GetIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	if i.WorkspaceID != a.wsID {
		return nil, &store.WorkspaceMismatchError{WorkspaceID: i.WorkspaceID}
	}
	return i, nil
}

func (a workspaceStoreAdapter) CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error) {
	return a.unscopedWorkspaceStore.CreateIssue(ctx, a.wsID, in, authorID)
}

func (a workspaceStoreAdapter) requireIssue(ctx context.Context, id int64) error {
	_, err := a.GetIssue(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateIssue(ctx, id, in)
}

func (a workspaceStoreAdapter) SetIssueStatus(ctx context.Context, id int64, status string) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.SetIssueStatus(ctx, id, status)
}

func (a workspaceStoreAdapter) DeleteIssue(ctx context.Context, id int64) error {
	if err := a.requireIssue(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.DeleteIssue(ctx, id)
}

func (a workspaceStoreAdapter) ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error) {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return nil, err
	}
	return a.unscopedWorkspaceStore.ListComments(ctx, issueID)
}

func (a workspaceStoreAdapter) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return 0, err
	}
	return a.unscopedWorkspaceStore.CreateComment(ctx, issueID, body, authorID)
}

func (a workspaceStoreAdapter) UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateCommentVersion(ctx, issueID, commentID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteComment(ctx context.Context, issueID, commentID int64) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.DeleteComment(ctx, issueID, commentID)
}

func (a workspaceStoreAdapter) SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	if err := a.requireIssue(ctx, issueID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.SetCommentHidden(ctx, issueID, commentID, reason)
}

func (a workspaceStoreAdapter) ListLabels(ctx context.Context, kind string) ([]*store.Label, error) {
	return a.unscopedWorkspaceStore.ListLabels(ctx, a.wsID, kind)
}

func (a workspaceStoreAdapter) ListArchivedLabels(ctx context.Context, kind string) ([]*store.Label, error) {
	return a.unscopedWorkspaceStore.ListArchivedLabels(ctx, a.wsID, kind)
}

func (a workspaceStoreAdapter) GetLabel(ctx context.Context, id int64) (*store.Label, error) {
	l, err := a.unscopedWorkspaceStore.GetLabel(ctx, id)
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
	return a.unscopedWorkspaceStore.CreateLabel(ctx, wsID, kind, in)
}

func (a workspaceStoreAdapter) requireLabel(ctx context.Context, id int64) error {
	_, err := a.GetLabel(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error {
	if err := a.requireLabel(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateLabel(ctx, id, in)
}

func (a workspaceStoreAdapter) ArchiveLabel(ctx context.Context, id int64, archived bool) error {
	if err := a.requireLabel(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.ArchiveLabel(ctx, id, archived)
}

func (a workspaceStoreAdapter) ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error) {
	return a.unscopedWorkspaceStore.ListDiscussions(ctx, a.wsID, f)
}

func (a workspaceStoreAdapter) GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error) {
	d, err := a.unscopedWorkspaceStore.GetDiscussion(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.WorkspaceID != a.wsID {
		return nil, &store.WorkspaceMismatchError{WorkspaceID: d.WorkspaceID}
	}
	return d, nil
}

func (a workspaceStoreAdapter) CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error) {
	return a.unscopedWorkspaceStore.CreateDiscussion(ctx, a.wsID, in, authorID)
}

func (a workspaceStoreAdapter) requireDiscussion(ctx context.Context, id int64) error {
	_, err := a.GetDiscussion(ctx, id)
	return err
}

func (a workspaceStoreAdapter) UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error {
	if err := a.requireDiscussion(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateDiscussion(ctx, id, in)
}

func (a workspaceStoreAdapter) DeleteDiscussion(ctx context.Context, id int64) error {
	if err := a.requireDiscussion(ctx, id); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.DeleteDiscussion(ctx, id)
}

func (a workspaceStoreAdapter) ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return nil, err
	}
	return a.unscopedWorkspaceStore.ListDiscussionThreads(ctx, discussionID)
}

func (a workspaceStoreAdapter) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	return a.unscopedWorkspaceStore.CreateDiscussionThread(ctx, discussionID, body, authorID)
}

func (a workspaceStoreAdapter) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	return a.unscopedWorkspaceStore.CreateDiscussionComment(ctx, discussionID, threadID, body, authorID)
}

func (a workspaceStoreAdapter) SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.SetThreadAnswer(ctx, discussionID, threadID, answer)
}

func (a workspaceStoreAdapter) UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateDiscussionThreadVersion(ctx, discussionID, threadID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.DeleteDiscussionThread(ctx, discussionID, threadID)
}

func (a workspaceStoreAdapter) SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.SetDiscussionThreadHidden(ctx, discussionID, threadID, reason)
}

func (a workspaceStoreAdapter) UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.UpdateDiscussionCommentVersion(ctx, discussionID, threadID, commentID, body, expectedVersion)
}

func (a workspaceStoreAdapter) DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.DeleteDiscussionComment(ctx, discussionID, threadID, commentID)
}

func (a workspaceStoreAdapter) SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	if err := a.requireDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return a.unscopedWorkspaceStore.SetDiscussionCommentHidden(ctx, discussionID, threadID, commentID, reason)
}
