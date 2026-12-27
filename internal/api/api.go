// Package api implements the JSON Web API under /api/v1
// (docs/sketch/ja/cli-and-web-api.md, Phase 2). It is a thin machine-facing
// surface over the same store the HTML app uses: DTOs are wire types kept
// separate from the store's domain types, and authentication is Bearer
// tokens mounted fail-closed (no usable token, no /api/v1). Two credential
// kinds are accepted: a single shared env token (writes stay anonymous)
// and per-user api_tokens rows (writes carry the user's author_id).
//
//declscope:core

package api

import (
	"context"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// AuthStore resolves Bearer tokens into users.
type AuthStore interface {
	APITokenUser(ctx context.Context, token string) (*store.User, error)
}

// WorkspaceAdminStore is the global workspace registry used by /api/v1/workspaces
// and by scoped routing.
type WorkspaceAdminStore interface {
	ListWorkspaces(ctx context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	WorkspaceBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	CreateWorkspace(ctx context.Context, in store.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
}

// DiscussionCategoryStore reads the global discussion category master data.
type DiscussionCategoryStore interface {
	ListDiscussionCategories(ctx context.Context) ([]*store.DiscussionCategory, error)
}

// PullRequestStore is the workspace-independent pull-request contract used by
// /api/v1/pulls. It intentionally omits local-only store verbs (MarkMerged)
// and non-versioned comment updates the API never exposes.
type PullRequestStore interface {
	ListPullRequests(ctx context.Context, f store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*store.PullRequest, error)
	CreatePullRequest(ctx context.Context, in store.PRInput, authorID int64, pin func(prID int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in store.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	ReserveMerge(ctx context.Context, id int64) (int64, error)
	ReleaseMerge(ctx context.Context, id int64, token int64) error
	MarkMergedWithReservation(ctx context.Context, id int64, mi store.PRMergeInfo, token int64) error
	ListPRComments(ctx context.Context, prID int64) ([]*store.PRComment, error)
	GetPRComment(ctx context.Context, prID, commentID int64) (*store.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, authorID int64) (int64, error)
	UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error
}

// Dependencies are the API's global persistence capabilities, split by the
// role that consumes them. Production normally assigns the same *store.Store
// to every field; keeping the fields separate is what prevents one route
// group from depending on another group's contract.
type Dependencies struct {
	Auth        AuthStore
	Workspaces  WorkspaceAdminStore
	Categories  DiscussionCategoryStore
	PullRequest PullRequestStore
}

// New returns the /api/v1 handler; every request must carry
// "Authorization: Bearer <token>". envToken is the optional shared
// credential (constant-time compared; its requests are anonymous); any
// other token is resolved through the store's api_tokens table and its
// requests run as that user.
func New(deps Dependencies, envToken string, repo *gitrepo.Repo, workspaceStore WorkspaceStoreFactory) http.Handler {
	h := &handler{
		workspaces:     deps.Workspaces,
		categories:     deps.Categories,
		pullRequest:    deps.PullRequest,
		repo:           repo,
		workspaceStore: workspaceStore,
	}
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

	return bearerAuth(envToken, deps.Auth, mux)
}
