// Package api implements the JSON Web API under /api/v1
// (docs/sketch/ja/cli-and-web-api.md, Phase 2). It is a thin machine-facing
// surface over the same store the HTML app uses: DTOs are wire types kept
// separate from the store's domain types, and authentication is Bearer
// tokens mounted fail-closed (no usable token, no /api/v1). Two credential
// kinds are accepted: a single shared env token (writes stay anonymous)
// and per-user api_tokens rows (writes carry the user's author_id).
package api

import (
	"context"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// Store is the consumer-side persistence contract the API needs.
// *store.Store satisfies it automatically; tests may substitute a fake.
type Store interface {
	ListIssues(ctx context.Context, wsID int64, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	GetIssueInWorkspace(ctx context.Context, wsID, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, wsID int64, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	PatchIssueInWorkspace(ctx context.Context, wsID, id int64, patch store.IssuePatch) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	GetComment(ctx context.Context, issueID, commentID int64) (*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	LabelByName(ctx context.Context, wsID int64, kind, name string) (*store.Label, error)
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
	UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string) error
	UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error
	DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error
	SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error
	UpdateDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64, body string) error
	UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error
	DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error
	SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error
	ListDiscussionCategories(ctx context.Context) ([]*store.DiscussionCategory, error)
	ListWorkspaces(ctx context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	WorkspaceBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	CreateWorkspace(ctx context.Context, in store.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
	APITokenUser(ctx context.Context, token string) (*store.User, error)

	// Pull requests — workspace-independent (docs/sketch/ja/
	// pull-requests.md §6). These mount only with a *gitrepo.Repo.
	ListPullRequests(ctx context.Context, f store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*store.PullRequest, error)
	CreatePullRequest(ctx context.Context, in store.PRInput, authorID int64, pin func(prID int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in store.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	MarkMerged(ctx context.Context, id int64, mi store.PRMergeInfo) error
	ReserveMerge(ctx context.Context, id int64) (int64, error)
	ReleaseMerge(ctx context.Context, id int64, token int64) error
	MarkMergedWithReservation(ctx context.Context, id int64, mi store.PRMergeInfo, token int64) error
	ListPRComments(ctx context.Context, prID int64) ([]*store.PRComment, error)
	GetPRComment(ctx context.Context, prID, commentID int64) (*store.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, authorID int64) (int64, error)
	UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error
	UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error
}

// New returns the /api/v1 handler; every request must carry
// "Authorization: Bearer <token>". envToken is the optional shared
// credential (constant-time compared; its requests are anonymous); any
// other token is resolved through the store's api_tokens table and its
// requests run as that user.
func New(st Store, envToken string, repo *gitrepo.Repo) http.Handler {
	h := &handler{store: st, repo: repo}
	mux := http.NewServeMux()

	// Routes are registered methodless per path and dispatched on
	// r.Method: method-scoped patterns would only 405 when no catch-all
	// matches, while a methodless catch-all would eat them into a 404.
	// Dispatching here gives both — known path + wrong method → 405,
	// unknown path → JSON 404 via the "/api/v1/" subtree below.
	// Workspace-scoped resources live under /w/{slug}; the workspace-less
	// /issues and /discussions paths are gone (a 404, not a redirect — API
	// callers should be updated, docs/sketch/ja/workspaces.md). Labels are
	// workspace-scoped too (shared master rows ride along); only
	// discussion categories stay global.
	for _, table := range []routeTable{
		h.workspaceRoutes(),
		h.labelRoutes(),
		h.issueRoutes(),
		h.commentRoutes(),
		h.discussionRoutes(),
	} {
		addRouteTable(mux, table)
	}

	// Pull requests mount only when the server has a git repo — on a
	// repo-less deployment /api/v1/pulls* falls to the JSON 404 below,
	// matching the HTML nav's hidden link.
	if repo != nil {
		addRouteTable(mux, h.pullRoutes())
	}

	// Anything else under /api/v1 is a JSON 404 (HTML 404s would confuse
	// non-browser clients).
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Not found.", nil)
	})

	return bearerAuth(envToken, st, mux)
}
