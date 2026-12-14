//declscope:shared

package api

import (
	"context"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// issueStore is the workspace-scoped issue resource contract.
type issueStore interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	PatchIssue(ctx context.Context, id int64, patch store.IssuePatch) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
}

// issueCommentStore is the workspace-scoped issue-comment resource contract.
type issueCommentStore interface {
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	GetComment(ctx context.Context, issueID, commentID int64) (*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
}

// labelResolver is the read-only label lookup issue/discussion writes need.
type labelResolver interface {
	LabelByName(ctx context.Context, kind, name string) (*store.Label, error)
}

// labelStore is the workspace-scoped label administration contract.
type labelStore interface {
	labelResolver
	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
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

// issueWorkspaceStore is the role contract used by the issue endpoints:
// issues plus the comments they render/create and label-name resolution.
type issueWorkspaceStore interface {
	issueStore
	issueCommentStore
	labelResolver
}

// discussionWorkspaceStore is the role contract used by discussion endpoints:
// discussions, their threads/replies, and label-name resolution.
type discussionWorkspaceStore interface {
	discussionStore
	discussionThreadStore
	labelResolver
}

// WorkspaceStore is the complete scoped product the composition root must be
// able to build. Route handlers depend on the smaller role contracts above;
// this composite exists only so one factory can carry the scoped implementation
// through routing before it is narrowed.
type WorkspaceStore interface {
	issueStore
	issueCommentStore
	labelStore
	discussionStore
	discussionThreadStore
}

// WorkspaceStoreFactory builds the workspace-bound store for an already
// resolved workspace. The composition root owns the binding; handlers only
// see the scoped contract.
type WorkspaceStoreFactory func(ws *store.Workspace) WorkspaceStore

//declscope:private
type scopedWorkspaceHandler func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore)

// scoped resolves the {ws} path segment into its workspace (a JSON 404 on
// a miss), binds the store to that workspace, and calls fn.
//
//declscope:private
func (h *handler) scoped(fn scopedWorkspaceHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.workspaces.WorkspaceRefBySlug(r.Context(), r.PathValue("ws"))
		if err != nil {
			h.storeError(w, err)
			return
		}
		fn(w, r, ws, h.workspaceStore(ws))
	}
}

func (h *handler) scopedIssues(fn func(http.ResponseWriter, *http.Request, *store.Workspace, issueWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

func (h *handler) scopedIssueComments(fn func(http.ResponseWriter, *http.Request, *store.Workspace, issueCommentStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

func (h *handler) scopedLabels(fn func(http.ResponseWriter, *http.Request, *store.Workspace, labelStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

func (h *handler) scopedDiscussions(fn func(http.ResponseWriter, *http.Request, *store.Workspace, discussionWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

func (h *handler) scopedDiscussionThreads(fn func(http.ResponseWriter, *http.Request, *store.Workspace, discussionThreadStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}
