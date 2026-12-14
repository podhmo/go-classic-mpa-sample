//declscope:shared

package api

import (
	"context"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// WorkspaceStore is the workspace-bound persistence contract used by
// /w/{slug} routes. Unlike Store, workspace scope is part of the value:
// callers do not pass wsID around or repeat membership checks.
type WorkspaceStore interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	PatchIssue(ctx context.Context, id int64, patch store.IssuePatch) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	GetComment(ctx context.Context, issueID, commentID int64) (*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error

	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	LabelByName(ctx context.Context, kind, name string) (*store.Label, error)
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

//declscope:private
type scopedWorkspaceHandler func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore)

// scoped resolves the {ws} path segment into its workspace (a JSON 404 on
// a miss), binds the store to that workspace, and calls fn.
func (h *handler) scoped(fn scopedWorkspaceHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.store.WorkspaceRefBySlug(r.Context(), r.PathValue("ws"))
		if err != nil {
			h.storeError(w, err)
			return
		}
		fn(w, r, ws, h.workspaceStore(ws))
	}
}
