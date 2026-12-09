// Package api implements the JSON Web API under /api/v1
// (docs/sketch/ja/cli-and-web-api.md, Phase 2). It is a thin machine-facing
// compatibility surface: production reads and writes through Laravel's
// database/actions, while the standalone classic comparison implementation
// uses the legacy store. DTOs are wire types kept separate from the store's
// domain types, and authentication is Bearer tokens mounted fail-closed (no
// usable token, no /api/v1). Two credential kinds are accepted: a single
// shared env token (writes stay anonymous) and per-user api_tokens rows
// (writes carry the user's author_id).
package api

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	workspaceLookup "github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

// Store is the consumer-side persistence contract the classic standalone API
// needs. *store.Store satisfies it automatically; the production Laravel mount
// does not use it.
type Store interface {
	ListIssues(ctx context.Context, wsID int64, f legacycontract.ListFilter) ([]*legacycontract.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*legacycontract.Issue, error)
	GetIssueInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Issue, error)
	CreateIssue(ctx context.Context, wsID int64, in legacycontract.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in legacycontract.IssueInput) error
	PatchIssueInWorkspace(ctx context.Context, wsID, id int64, patch legacycontract.IssuePatch) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*legacycontract.Comment, error)
	GetComment(ctx context.Context, issueID, commentID int64) (*legacycontract.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, wsID int64, kind string) ([]*legacycontract.Label, error)
	GetLabel(ctx context.Context, id int64) (*legacycontract.Label, error)
	LabelByName(ctx context.Context, wsID int64, kind, name string) (*legacycontract.Label, error)
	CreateLabel(ctx context.Context, wsID int64, kind string, in legacycontract.LabelInput) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in legacycontract.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
	ListDiscussions(ctx context.Context, wsID int64, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*legacycontract.Discussion, error)
	CreateDiscussion(ctx context.Context, wsID int64, in legacycontract.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in legacycontract.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*legacycontract.DiscussionThread, error)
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
	ListDiscussionCategories(ctx context.Context) ([]*legacycontract.DiscussionCategory, error)
	ListWorkspaces(ctx context.Context) ([]*legacycontract.Workspace, error)
	WorkspaceRefBySlug(ctx context.Context, slug string) (*legacycontract.Workspace, error)
	WorkspaceBySlug(ctx context.Context, slug string) (*legacycontract.Workspace, error)
	CreateWorkspace(ctx context.Context, in legacycontract.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
	APITokenUser(ctx context.Context, token string) (*legacycontract.User, error)

	// Pull requests — workspace-independent (docs/sketch/ja/
	// pull-requests.md §6). These mount only with a *gitrepo.Repo.
	ListPullRequests(ctx context.Context, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*legacycontract.PullRequest, error)
	CreatePullRequest(ctx context.Context, in legacycontract.PRInput, authorID int64, pin func(prID int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in legacycontract.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	MarkMerged(ctx context.Context, id int64, mi legacycontract.PRMergeInfo) error
	ReserveMerge(ctx context.Context, id int64) (int64, error)
	ReleaseMerge(ctx context.Context, id int64, token int64) error
	MarkMergedWithReservation(ctx context.Context, id int64, mi legacycontract.PRMergeInfo, token int64) error
	ListPRComments(ctx context.Context, prID int64) ([]*legacycontract.PRComment, error)
	GetPRComment(ctx context.Context, prID, commentID int64) (*legacycontract.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in legacycontract.PRCommentInput, authorID int64) (int64, error)
	UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error
	UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error
}

const (
	// maxBodyBytes caps JSON request bodies, matching the HTML form limit.
	maxBodyBytes = 1 << 20 // 1 MiB
	// defaultPerPage matches the HTML list's fixed page size.
	defaultPerPage = 20
	maxPerPage     = 100
)

// NewLaravel returns the production /api/v1 handler bound to Laravel's
// database. Every request must carry "Authorization: Bearer <token>". envToken
// is the optional shared credential (constant-time compared; its requests are
// anonymous); any other token is resolved through api_tokens and its requests
// run as that user.
func NewLaravel(envToken string, repo gitrepo.PullOperations, database *db.DB) http.Handler {
	if database == nil {
		panic("api: NewLaravel requires a database")
	}
	return newHandler(nil, envToken, repo, database)
}

// NewClassic returns the standalone classic /api/v1 handler backed by the
// legacy store. It belongs to the comparison corpus and direct mounts, not to
// production composition.
func NewClassic(st Store, envToken string, repo gitrepo.PullOperations) http.Handler {
	if st == nil {
		panic("api: NewClassic requires a store")
	}
	return newHandler(st, envToken, repo, nil)
}

func newHandler(st Store, envToken string, repo gitrepo.PullOperations, database *db.DB) http.Handler {
	if concrete, ok := repo.(*gitrepo.Repo); ok && concrete == nil {
		repo = nil
	}
	h := &handler{store: st, repo: repo, database: database}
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
	routes := map[string]map[string]http.HandlerFunc{
		"/api/v1/workspaces":            {"GET": h.listWorkspaces, "POST": h.createWorkspace},
		"/api/v1/workspaces/{slug}":     {"GET": h.getWorkspace, "DELETE": h.deleteWorkspace},
		"/api/v1/discussion-categories": {"GET": h.listDiscussionCategories},

		"/api/v1/w/{ws}/labels":      {"GET": h.scoped(h.listLabels), "POST": h.scoped(h.createLabel)},
		"/api/v1/w/{ws}/labels/{id}": {"PATCH": h.scoped(h.updateLabel), "DELETE": h.scoped(h.deleteLabel)},

		"/api/v1/w/{ws}/issues":               {"GET": h.scoped(h.listIssues), "POST": h.scoped(h.createIssue)},
		"/api/v1/w/{ws}/issues/{id}":          {"GET": h.scoped(h.getIssue), "PATCH": h.scoped(h.updateIssue), "DELETE": h.scoped(h.deleteIssue)},
		"/api/v1/w/{ws}/issues/{id}/status":   {"POST": h.scoped(h.setIssueStatus)},
		"/api/v1/w/{ws}/issues/{id}/comments": {"POST": h.scoped(h.createComment)},
		// Comment moderation (internal/api/comments.go): PATCH/DELETE on
		// the comment itself, hide/unhide as explicit action POSTs.
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}":        {"PATCH": h.scoped(h.updateComment), "DELETE": h.scoped(h.deleteComment)},
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}/hide":   {"POST": h.scoped(h.hideComment)},
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}/unhide": {"POST": h.scoped(h.unhideComment)},
		"/api/v1/w/{ws}/issues/{id}/markdown":              {"GET": h.scoped(h.issueMarkdown)},

		"/api/v1/w/{ws}/discussions":                             {"GET": h.scoped(h.listDiscussions), "POST": h.scoped(h.createDiscussion)},
		"/api/v1/w/{ws}/discussions/{id}":                        {"GET": h.scoped(h.getDiscussion), "PATCH": h.scoped(h.updateDiscussion), "DELETE": h.scoped(h.deleteDiscussion)},
		"/api/v1/w/{ws}/discussions/{id}/markdown":               {"GET": h.scoped(h.discussionMarkdown)},
		"/api/v1/w/{ws}/discussions/{id}/threads":                {"POST": h.scoped(h.createDiscussionThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments": {"POST": h.scoped(h.createDiscussionComment)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/answer":   {"POST": h.scoped(h.setThreadAnswer)},
		// Thread and reply moderation — same shapes as issue comments.
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}":                       {"PATCH": h.scoped(h.updateThread), "DELETE": h.scoped(h.deleteThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/hide":                  {"POST": h.scoped(h.hideThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/unhide":                {"POST": h.scoped(h.unhideThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}":        {"PATCH": h.scoped(h.updateReply), "DELETE": h.scoped(h.deleteReply)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}/hide":   {"POST": h.scoped(h.hideReply)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}/unhide": {"POST": h.scoped(h.unhideReply)},
	}
	for path, methods := range routes {
		mux.HandleFunc(path, methodDispatch(methods))
	}

	// Pull requests mount only when the server has a git repo — on a
	// repo-less deployment /api/v1/pulls* falls to the JSON 404 below,
	// matching the HTML nav's hidden link.
	if repo != nil {
		for path, methods := range map[string]map[string]http.HandlerFunc{
			"/api/v1/pulls":                            {"GET": h.listPulls, "POST": h.createPull},
			"/api/v1/pulls/{id}":                       {"GET": h.getPull, "PATCH": h.updatePull, "DELETE": h.deletePull},
			"/api/v1/pulls/{id}/comments":              {"GET": h.listPRComments, "POST": h.createPRComment},
			"/api/v1/pulls/{id}/comments/{cid}":        {"PATCH": h.updatePRComment, "DELETE": h.deletePRComment},
			"/api/v1/pulls/{id}/comments/{cid}/hide":   {"POST": h.hidePRComment},
			"/api/v1/pulls/{id}/comments/{cid}/unhide": {"POST": h.unhidePRComment},
			"/api/v1/pulls/{id}/status":                {"POST": h.setPullStatus},
			"/api/v1/pulls/{id}/repair-pin":            {"POST": h.repairPullPin},
			"/api/v1/pulls/{id}/merge":                 {"POST": h.mergePull},
			"/api/v1/pulls/{id}/diff":                  {"GET": h.pullDiff},
			"/api/v1/pulls/{id}/markdown":              {"GET": h.pullMarkdown},
		} {
			mux.HandleFunc(path, methodDispatch(methods))
		}
	}

	// Anything else under /api/v1 is a JSON 404 (HTML 404s would confuse
	// non-browser clients).
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Not found.", nil)
	})

	return bearerAuth(envToken, st, database, mux)
}

// methodDispatch runs the handler registered for r.Method, or answers 405
// with an Allow header when the path exists but not the method.
func methodDispatch(methods map[string]http.HandlerFunc) http.HandlerFunc {
	var names []string
	for m := range methods {
		names = append(names, m)
	}
	// HEAD is accepted wherever GET is (mapped below) — list it like the
	// std mux does so the Allow header tells the truth.
	if _, ok := methods[http.MethodGet]; ok {
		names = append(names, http.MethodHead)
	}
	slices.Sort(names)
	allow := strings.Join(names, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		// HEAD rides on GET, like the std mux's method-scoped patterns;
		// the server strips the body on the way out.
		m := r.Method
		if m == http.MethodHead {
			m = http.MethodGet
		}
		if fn, ok := methods[m]; ok {
			fn(w, r)
			return
		}
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.", nil)
	}
}

// bearerAuth rejects requests whose Authorization header is not
// "Bearer <token>". The shared env token is compared in constant time and
// authenticates as anonymous (actor id 0); anything else is looked up in
// api_tokens, where the row's user becomes the request's actor. The header
// check is case-insensitive per RFC 9110 field-name and auth-scheme rules.
func bearerAuth(envToken string, st Store, database *db.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || got == "" {
			writeError(w, http.StatusUnauthorized, "Unauthorized.", nil)
			return
		}
		var actorID int64
		if envToken != "" && subtle.ConstantTimeCompare([]byte(got), []byte(envToken)) == 1 {
			actorID = 0 // shared token: no user identity, writes stay anonymous
		} else {
			var err error
			if database == nil {
				var u *legacycontract.User
				u, err = st.APITokenUser(r.Context(), got)
				if err == nil {
					actorID = u.ID
				}
			} else {
				var u *models.User
				u, err = actions.APITokenUser(database.Context(r.Context()), got)
				if err == nil {
					actorID = u.ID
				}
			}
			if err != nil {
				if isNotFound(err) {
					writeError(w, http.StatusUnauthorized, "Unauthorized.", nil)
				} else {
					writeError(w, http.StatusInternalServerError, "Internal server error.", nil)
				}
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actorID)))
	})
}

// isNotFound accepts both the production sql.ErrNoRows convention and the
// legacy store sentinel while the classic compatibility implementation remains.
func isNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows) || errors.Is(err, legacycontract.ErrNotFound)
}

// isEither accepts a production action error or its frozen legacy-store
// counterpart, keeping one API mapping while both implementations exist.
func isEither(err, production, legacy error) bool {
	return errors.Is(err, production) || errors.Is(err, legacy)
}

// actorKey is the context key under which bearerAuth stores the resolved
// user id (0 = anonymous).
type actorKey struct{}

// actorID returns the authenticated user id for the request, or 0 when the
// request used the shared env token (anonymous writes).
func actorID(r *http.Request) int64 {
	id, _ := r.Context().Value(actorKey{}).(int64)
	return id
}

type handler struct {
	store    Store
	repo     gitrepo.PullOperations // nil → /api/v1/pulls* unmounted
	database *db.DB
}

func legacyWorkspace(ws *models.Workspace) *legacycontract.Workspace {
	if ws == nil {
		return nil
	}
	return &legacycontract.Workspace{
		ID:              ws.ID,
		Slug:            ws.Slug,
		Name:            ws.Name,
		Description:     ws.Description,
		CreatedAt:       ws.CreatedAt,
		IssueCount:      ws.IssuesCount,
		DiscussionCount: ws.DiscussionsCount,
	}
}

func legacyWorkspaces(workspaces []*models.Workspace) []*legacycontract.Workspace {
	out := make([]*legacycontract.Workspace, 0, len(workspaces))
	for _, ws := range workspaces {
		out = append(out, legacyWorkspace(ws))
	}
	return out
}

func legacyWorkspaceValue(ws *models.Workspace, err error) (*legacycontract.Workspace, error) {
	if err != nil {
		return nil, err
	}
	return legacyWorkspace(ws), nil
}

func legacyWorkspacesValue(workspaces []*models.Workspace, err error) ([]*legacycontract.Workspace, error) {
	if err != nil {
		return nil, err
	}
	return legacyWorkspaces(workspaces), nil
}

func (h *handler) listWorkspacesRead(r *http.Request) ([]*legacycontract.Workspace, error) {
	if h.database == nil {
		return h.store.ListWorkspaces(r.Context())
	}
	return legacyWorkspacesValue(workspaceLookup.List(h.database.Context(r.Context())))
}

func (h *handler) workspaceBySlugRead(r *http.Request, slug string) (*legacycontract.Workspace, error) {
	if h.database == nil {
		return h.store.WorkspaceBySlug(r.Context(), slug)
	}
	return legacyWorkspaceValue(workspaceLookup.BySlug(h.database.Context(r.Context()), slug))
}

func (h *handler) workspaceRefBySlugRead(r *http.Request, slug string) (*legacycontract.Workspace, error) {
	if h.database == nil {
		return h.store.WorkspaceRefBySlug(r.Context(), slug)
	}
	return legacyWorkspaceValue(workspaceLookup.RefBySlug(h.database.Context(r.Context()), slug))
}

func (h *handler) createWorkspaceWrite(r *http.Request, input legacycontract.WorkspaceInput) (int64, error) {
	if h.database == nil {
		return h.store.CreateWorkspace(r.Context(), input)
	}
	workspace, err := actions.CreateWorkspace(h.database.Context(r.Context()), actions.WorkspaceInput{Slug: input.Slug, Name: input.Name, Description: input.Description})
	if err != nil {
		return 0, err
	}
	return workspace.ID, nil
}

func (h *handler) deleteWorkspaceWrite(r *http.Request, slug string) error {
	if h.database == nil {
		return h.store.DeleteWorkspace(r.Context(), slug)
	}
	return actions.DeleteWorkspace(h.database.Context(r.Context()), slug)
}

func (h *handler) listIssuesRead(r *http.Request, wsID int64, f legacycontract.ListFilter) ([]*legacycontract.Issue, int, error) {
	if h.database == nil {
		return h.store.ListIssues(r.Context(), wsID, f)
	}
	issues, total, err := issueload.ListIssues(h.database.Context(r.Context()), wsID, legacyconv.IssueFilter(f))
	return legacyconv.Issues(issues), total, err
}

func (h *handler) issueInWorkspaceRead(r *http.Request, wsID, id int64) (*legacycontract.Issue, error) {
	if h.database == nil {
		issue, err := h.store.GetIssue(r.Context(), id)
		if err != nil {
			return nil, err
		}
		if issue.WorkspaceID != wsID {
			return nil, legacycontract.ErrNotFound
		}
		return issue, nil
	}
	issue, err := issueload.IssueInWorkspace(h.database.Context(r.Context()), wsID, id)
	return legacyconv.Issue(issue), err
}

func (h *handler) issueCommentsRead(r *http.Request, issueID int64) ([]*legacycontract.Comment, error) {
	if h.database == nil {
		return h.store.ListComments(r.Context(), issueID)
	}
	comments, err := issueload.ListComments(h.database.Context(r.Context()), issueID)
	return legacyconv.Comments(comments), err
}

func legacyLabelModel(label *models.Label) *legacycontract.Label {
	if label == nil {
		return nil
	}
	var workspaceID int64
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return &legacycontract.Label{ID: label.ID, WorkspaceID: workspaceID, Kind: label.Kind, Name: label.Name, Color: label.Color, Version: label.Version, Archived: label.Archived}
}

func legacyLabelModels(labels []*models.Label) []*legacycontract.Label {
	out := make([]*legacycontract.Label, 0, len(labels))
	for _, label := range labels {
		out = append(out, legacyLabelModel(label))
	}
	return out
}

func legacyLabelValue(label *models.Label, err error) (*legacycontract.Label, error) {
	if err != nil {
		return nil, err
	}
	return legacyLabelModel(label), nil
}

func legacyLabelsValue(labels []*models.Label, err error) ([]*legacycontract.Label, error) {
	if err != nil {
		return nil, err
	}
	return legacyLabelModels(labels), nil
}

func actionLabelInput(input legacycontract.LabelInput) actions.LabelInput {
	return actions.LabelInput{Name: input.Name, Color: input.Color, ExpectedVersion: input.ExpectedVersion}
}

func (h *handler) labelByNameRead(r *http.Request, wsID int64, kind, name string) (*legacycontract.Label, error) {
	if h.database == nil {
		return h.store.LabelByName(r.Context(), wsID, kind, name)
	}
	return legacyLabelValue(labelload.ByName(h.database.Context(r.Context()), wsID, kind, name))
}

func (h *handler) labelsRead(r *http.Request, wsID int64, kind string) ([]*legacycontract.Label, error) {
	if h.database == nil {
		return h.store.ListLabels(r.Context(), wsID, kind)
	}
	return legacyLabelsValue(labelload.Visible(h.database.Context(r.Context()), wsID, kind, false))
}

func (h *handler) listDiscussionsRead(r *http.Request, wsID int64, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error) {
	if h.database == nil {
		return h.store.ListDiscussions(r.Context(), wsID, f)
	}
	discussions, total, err := discussionload.ListDiscussions(h.database.Context(r.Context()), wsID, legacyconv.DiscussionFilter(f))
	return legacyconv.Discussions(discussions), total, err
}

func (h *handler) discussionInWorkspaceRead(r *http.Request, wsID, id int64) (*legacycontract.Discussion, error) {
	if h.database == nil {
		discussion, err := h.store.GetDiscussion(r.Context(), id)
		if err != nil {
			return nil, err
		}
		if discussion.WorkspaceID != wsID {
			return nil, legacycontract.ErrNotFound
		}
		return discussion, nil
	}
	discussion, err := discussionload.DiscussionInWorkspace(h.database.Context(r.Context()), wsID, id)
	return legacyconv.Discussion(discussion), err
}

func (h *handler) discussionDetailRead(r *http.Request, wsID, id int64) (*legacycontract.Discussion, []*legacycontract.DiscussionThread, error) {
	if h.database == nil {
		discussion, err := h.discussionInWorkspaceRead(r, wsID, id)
		if err != nil {
			return nil, nil, err
		}
		threads, err := h.store.ListDiscussionThreads(r.Context(), id)
		if err != nil {
			return nil, nil, err
		}
		return discussion, threads, nil
	}
	discussion, threads, err := discussionload.DetailInWorkspace(h.database.Context(r.Context()), wsID, id)
	return legacyconv.Discussion(discussion), legacyconv.DiscussionThreads(threads), err
}

func (h *handler) discussionCategoriesRead(r *http.Request) ([]*legacycontract.DiscussionCategory, error) {
	if h.database == nil {
		return h.store.ListDiscussionCategories(r.Context())
	}
	categories, err := discussionload.ListCategories(h.database.Context(r.Context()))
	return legacyconv.DiscussionCategories(categories), err
}

func (h *handler) discussionThreadRead(r *http.Request, discussionID, threadID int64) (*legacycontract.DiscussionThread, error) {
	if h.database == nil {
		threads, err := h.store.ListDiscussionThreads(r.Context(), discussionID)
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
	thread, err := discussionload.ThreadInDiscussion(h.database.Context(r.Context()), discussionID, threadID)
	return legacyconv.DiscussionThread(thread), err
}

func (h *handler) discussionReplyRead(r *http.Request, discussionID, threadID, commentID int64) (*legacycontract.DiscussionComment, error) {
	if h.database == nil {
		thread, err := h.discussionThreadRead(r, discussionID, threadID)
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
	reply, err := discussionload.ReplyInThread(h.database.Context(r.Context()), discussionID, threadID, commentID)
	return legacyconv.DiscussionComment(reply), err
}

func (h *handler) createDiscussionWrite(r *http.Request, wsID int64, input legacycontract.DiscussionInput, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreateDiscussion(r.Context(), wsID, input, authorID)
	}
	discussion, err := actions.CreateDiscussion(h.database.Context(r.Context()), wsID, legacyconv.DiscussionInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return discussion.ID, nil
}

func (h *handler) updateDiscussionWrite(r *http.Request, id int64, input legacycontract.DiscussionInput) error {
	if h.database == nil {
		return h.store.UpdateDiscussion(r.Context(), id, input)
	}
	return actions.UpdateDiscussion(h.database.Context(r.Context()), id, legacyconv.DiscussionInput(input))
}

func (h *handler) deleteDiscussionWrite(r *http.Request, id int64) error {
	if h.database == nil {
		return h.store.DeleteDiscussion(r.Context(), id)
	}
	return actions.DeleteDiscussion(h.database.Context(r.Context()), id)
}

func (h *handler) createDiscussionThreadWrite(r *http.Request, discussionID int64, body string, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreateDiscussionThread(r.Context(), discussionID, body, authorID)
	}
	thread, err := actions.CreateDiscussionThread(h.database.Context(r.Context()), discussionID, body, authorID)
	if err != nil {
		return 0, err
	}
	return thread.ID, nil
}

func (h *handler) createDiscussionReplyWrite(r *http.Request, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreateDiscussionComment(r.Context(), discussionID, threadID, body, authorID)
	}
	reply, err := actions.CreateDiscussionReply(h.database.Context(r.Context()), discussionID, threadID, body, authorID)
	if err != nil {
		return 0, err
	}
	return reply.ID, nil
}

func (h *handler) setThreadAnswerWrite(r *http.Request, discussionID, threadID int64, answer bool) error {
	if h.database == nil {
		return h.store.SetThreadAnswer(r.Context(), discussionID, threadID, answer)
	}
	return actions.SetThreadAnswer(h.database.Context(r.Context()), discussionID, threadID, answer)
}

func (h *handler) updateDiscussionThreadWrite(r *http.Request, discussionID, threadID int64, body string, expectedVersion int64) error {
	if h.database == nil {
		return h.store.UpdateDiscussionThreadVersion(r.Context(), discussionID, threadID, body, expectedVersion)
	}
	return actions.UpdateDiscussionThread(h.database.Context(r.Context()), discussionID, threadID, body, expectedVersion)
}

func (h *handler) deleteDiscussionThreadWrite(r *http.Request, discussionID, threadID int64) error {
	if h.database == nil {
		return h.store.DeleteDiscussionThread(r.Context(), discussionID, threadID)
	}
	return actions.DeleteDiscussionThread(h.database.Context(r.Context()), discussionID, threadID)
}

func (h *handler) setDiscussionThreadHiddenWrite(r *http.Request, discussionID, threadID int64, reason string) error {
	if h.database == nil {
		return h.store.SetDiscussionThreadHidden(r.Context(), discussionID, threadID, reason)
	}
	return actions.SetDiscussionThreadHidden(h.database.Context(r.Context()), discussionID, threadID, reason)
}

func (h *handler) updateDiscussionReplyWrite(r *http.Request, discussionID, threadID, commentID int64, body string, expectedVersion int64) error {
	if h.database == nil {
		return h.store.UpdateDiscussionCommentVersion(r.Context(), discussionID, threadID, commentID, body, expectedVersion)
	}
	return actions.UpdateDiscussionReply(h.database.Context(r.Context()), discussionID, threadID, commentID, body, expectedVersion)
}

func (h *handler) deleteDiscussionReplyWrite(r *http.Request, discussionID, threadID, commentID int64) error {
	if h.database == nil {
		return h.store.DeleteDiscussionComment(r.Context(), discussionID, threadID, commentID)
	}
	return actions.DeleteDiscussionReply(h.database.Context(r.Context()), discussionID, threadID, commentID)
}

func (h *handler) setDiscussionReplyHiddenWrite(r *http.Request, discussionID, threadID, commentID int64, reason string) error {
	if h.database == nil {
		return h.store.SetDiscussionCommentHidden(r.Context(), discussionID, threadID, commentID, reason)
	}
	return actions.SetDiscussionReplyHidden(h.database.Context(r.Context()), discussionID, threadID, commentID, reason)
}

func (h *handler) listPullsRead(r *http.Request, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error) {
	if h.database == nil {
		return h.store.ListPullRequests(r.Context(), f)
	}
	pulls, total, err := pullload.ListPullRequests(h.database.Context(r.Context()), legacyconv.PullFilter(f))
	return legacyconv.Pulls(pulls), total, err
}

func (h *handler) pullRead(r *http.Request, id int64) (*legacycontract.PullRequest, error) {
	if h.database == nil {
		return h.store.GetPullRequest(r.Context(), id)
	}
	pull, err := pullload.PullByID(h.database.Context(r.Context()), id)
	return legacyconv.Pull(pull), err
}

func (h *handler) pullCommentsRead(r *http.Request, prID int64) ([]*legacycontract.PRComment, error) {
	if h.database == nil {
		return h.store.ListPRComments(r.Context(), prID)
	}
	comments, err := pullload.ListComments(h.database.Context(r.Context()), prID)
	return legacyconv.PullComments(comments), err
}

func (h *handler) pullCommentRead(r *http.Request, prID, commentID int64) (*legacycontract.PRComment, error) {
	if h.database == nil {
		return h.store.GetPRComment(r.Context(), prID, commentID)
	}
	comment, err := pullload.CommentInPull(h.database.Context(r.Context()), prID, commentID)
	return legacyconv.PullComment(comment), err
}

func (h *handler) createPullWrite(r *http.Request, input legacycontract.PRInput, authorID int64, pin func(int64) error) (int64, error) {
	if h.database == nil {
		return h.store.CreatePullRequest(r.Context(), input, authorID, pin)
	}
	return actions.CreatePull(h.database.Context(r.Context()), legacyconv.PullInput(input), authorID, pin)
}

func (h *handler) updatePullWrite(r *http.Request, id int64, input legacycontract.PRInput) error {
	if h.database == nil {
		return h.store.UpdatePullRequest(r.Context(), id, input)
	}
	return actions.UpdatePull(h.database.Context(r.Context()), id, legacyconv.PullInput(input))
}

func (h *handler) deletePullWrite(r *http.Request, id int64) error {
	if h.database == nil {
		return h.store.DeletePullRequest(r.Context(), id)
	}
	return actions.DeletePull(h.database.Context(r.Context()), id)
}

func (h *handler) closePullWrite(r *http.Request, pr *legacycontract.PullRequest) error {
	if h.database == nil {
		ctx := r.Context()
		headSHA, err := h.repo.RevParse(ctx, pr.HeadRef)
		if err != nil {
			headSHA = ""
		}
		if headSHA != "" {
			if err := h.repo.UpdatePin(ctx, pr.ID, headSHA); err != nil {
				return err
			}
		}
		mergeBase, _ := h.repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef)
		return h.store.ClosePullRequest(ctx, pr.ID, headSHA, mergeBase)
	}
	ctx := h.database.Context(r.Context())
	productionPull, err := pullload.PullByID(ctx, pr.ID)
	if err != nil {
		return err
	}
	return actions.ClosePull(ctx, h.repo, productionPull)
}

func (h *handler) reopenPullWrite(r *http.Request, id int64) error {
	if h.database == nil {
		return h.store.ReopenPullRequest(r.Context(), id)
	}
	return actions.ReopenPull(h.database.Context(r.Context()), id)
}

func (h *handler) createPRCommentWrite(r *http.Request, prID int64, input legacycontract.PRCommentInput, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreatePRComment(r.Context(), prID, input, authorID)
	}
	comment, err := actions.CreatePRComment(h.database.Context(r.Context()), prID, legacyconv.PullCommentInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (h *handler) updatePRCommentWrite(r *http.Request, prID, commentID int64, body string, expectedVersion int64) error {
	if h.database == nil {
		return h.store.UpdatePRCommentVersion(r.Context(), prID, commentID, body, expectedVersion)
	}
	return actions.UpdatePRComment(h.database.Context(r.Context()), prID, commentID, body, expectedVersion)
}

func (h *handler) deletePRCommentWrite(r *http.Request, prID, commentID int64) error {
	if h.database == nil {
		return h.store.DeletePRComment(r.Context(), prID, commentID)
	}
	return actions.DeletePRComment(h.database.Context(r.Context()), prID, commentID)
}

func (h *handler) setPRCommentHiddenWrite(r *http.Request, prID, commentID int64, reason string) error {
	if h.database == nil {
		return h.store.SetPRCommentHidden(r.Context(), prID, commentID, reason)
	}
	return actions.SetPRCommentHidden(h.database.Context(r.Context()), prID, commentID, reason)
}

func (h *handler) reservePullMergeWrite(ctx context.Context, id int64) (int64, error) {
	if h.database == nil {
		return h.store.ReserveMerge(ctx, id)
	}
	return actions.ReservePullMerge(h.database.Context(ctx), id)
}

func (h *handler) releasePullMergeWrite(ctx context.Context, id int64, token int64) error {
	if h.database == nil {
		return h.store.ReleaseMerge(ctx, id, token)
	}
	return actions.ReleasePullMerge(h.database.Context(ctx), id, token)
}

func (h *handler) markPullMergedWrite(ctx context.Context, id int64, info legacycontract.PRMergeInfo, token int64) error {
	if h.database == nil {
		return h.store.MarkMergedWithReservation(ctx, id, info, token)
	}
	return actions.MarkPullMergedWithReservation(h.database.Context(ctx), id, legacyconv.PullMergeInfo(info), token)
}

func (h *handler) labelByIDRead(r *http.Request, id int64) (*legacycontract.Label, error) {
	if h.database == nil {
		return h.store.GetLabel(r.Context(), id)
	}
	return legacyLabelValue(labelload.ByID(h.database.Context(r.Context()), id))
}

func (h *handler) createLabelWrite(r *http.Request, wsID int64, kind string, input legacycontract.LabelInput) (int64, error) {
	if h.database == nil {
		return h.store.CreateLabel(r.Context(), wsID, kind, input)
	}
	label, err := actions.CreateLabel(h.database.Context(r.Context()), wsID, kind, actionLabelInput(input))
	if err != nil {
		return 0, err
	}
	return label.ID, nil
}

func (h *handler) updateLabelWrite(r *http.Request, id int64, input legacycontract.LabelInput) error {
	if h.database == nil {
		return h.store.UpdateLabel(r.Context(), id, input)
	}
	return actions.UpdateLabel(h.database.Context(r.Context()), id, actionLabelInput(input))
}

func (h *handler) archiveLabelWrite(r *http.Request, id int64, archived bool) error {
	if h.database == nil {
		return h.store.ArchiveLabel(r.Context(), id, archived)
	}
	return actions.ArchiveLabel(h.database.Context(r.Context()), id, archived)
}

func (h *handler) issueCommentRead(r *http.Request, issueID, commentID int64) (*legacycontract.Comment, error) {
	if h.database == nil {
		return h.store.GetComment(r.Context(), issueID, commentID)
	}
	comment, err := issueload.CommentInIssue(h.database.Context(r.Context()), issueID, commentID)
	return legacyconv.Comment(comment), err
}

func (h *handler) createIssueWrite(r *http.Request, wsID int64, input legacycontract.IssueInput, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreateIssue(r.Context(), wsID, input, authorID)
	}
	issue, err := actions.CreateIssue(h.database.Context(r.Context()), wsID, legacyconv.IssueInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return issue.ID, nil
}

func (h *handler) patchIssueWrite(r *http.Request, wsID, id int64, patch legacycontract.IssuePatch) error {
	if h.database == nil {
		return h.store.PatchIssueInWorkspace(r.Context(), wsID, id, patch)
	}
	return actions.PatchIssue(h.database.Context(r.Context()), wsID, id, legacyconv.IssuePatch(patch))
}

func (h *handler) setIssueStatusWrite(r *http.Request, id int64, status string) error {
	if h.database == nil {
		return h.store.SetIssueStatus(r.Context(), id, status)
	}
	return actions.SetIssueStatus(h.database.Context(r.Context()), id, status)
}

func (h *handler) deleteIssueWrite(r *http.Request, id int64) error {
	if h.database == nil {
		return h.store.DeleteIssue(r.Context(), id)
	}
	return actions.DeleteIssue(h.database.Context(r.Context()), id)
}

func (h *handler) createCommentWrite(r *http.Request, issueID int64, body string, authorID int64) (int64, error) {
	if h.database == nil {
		return h.store.CreateComment(r.Context(), issueID, body, authorID)
	}
	comment, err := actions.CreateComment(h.database.Context(r.Context()), issueID, body, authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (h *handler) updateCommentWrite(r *http.Request, issueID, commentID int64, body string, expectedVersion int64) error {
	if h.database == nil {
		return h.store.UpdateCommentVersion(r.Context(), issueID, commentID, body, expectedVersion)
	}
	return actions.UpdateComment(h.database.Context(r.Context()), issueID, commentID, body, expectedVersion)
}

func (h *handler) deleteCommentWrite(r *http.Request, issueID, commentID int64) error {
	if h.database == nil {
		return h.store.DeleteComment(r.Context(), issueID, commentID)
	}
	return actions.DeleteComment(h.database.Context(r.Context()), issueID, commentID)
}

func (h *handler) setCommentHiddenWrite(r *http.Request, issueID, commentID int64, reason string) error {
	if h.database == nil {
		return h.store.SetCommentHidden(r.Context(), issueID, commentID, reason)
	}
	return actions.SetCommentHidden(h.database.Context(r.Context()), issueID, commentID, reason)
}

func userDTO(u *legacycontract.User) *User {
	if u == nil {
		return nil
	}
	return &User{ID: u.ID, Name: u.Name}
}

func fmtTime(t time.Time) string { return t.Format(time.RFC3339) }

// writeJSON answers with a JSON body. All API responses use the same
// envelope style: resources under their plural name, errors under "error".
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeMarkdown answers a text/markdown document — the thread export from
// internal/export, the API's one non-JSON representation. Errors keep the
// JSON envelope; only 200s carry markdown.
func writeMarkdown(w http.ResponseWriter, filename, doc string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	io.WriteString(w, doc)
}

// writeError emits {"error":{"message":..., "fields":{...}}} where fields
// is only present for per-field validation failures.
func writeError(w http.ResponseWriter, status int, message string, fields map[string]string) {
	e := map[string]any{"message": message}
	if len(fields) > 0 {
		e["fields"] = fields
	}
	writeJSON(w, status, map[string]any{"error": e})
}

// decodeBody reads a JSON object body; oversized or malformed bodies are a
// 400.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.", nil)
		return false
	}
	// A valid first object must be the whole body — extra JSON or garbage
	// after it is rejected rather than silently dropped.
	if dec.More() {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.", nil)
		return false
	}
	return true
}

// pathID parses a {id}-style path value; non-numeric or non-positive ids
// are a 404, matching the HTML handlers' treatment of parseID failures.
func (h *handler) pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return 0, false
	}
	return id, true
}

// parseIfMatch reads the optional update precondition. The API exposes
// versions as strong integer entity tags; absent or "*" means
// unconditional. Weak or malformed tags are rejected rather than silently
// downgraded to an unconditional write.
func parseIfMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "" || h == "*" {
		return 0, true
	}
	if strings.Contains(h, ",") || strings.HasPrefix(h, "W/") || len(h) < 2 || h[0] != '"' || h[len(h)-1] != '"' {
		writeError(w, http.StatusBadRequest, "If-Match must be one strong version tag.", nil)
		return 0, false
	}
	v, err := strconv.ParseInt(h[1:len(h)-1], 10, 64)
	if err != nil || v < 1 {
		writeError(w, http.StatusBadRequest, "If-Match must be one strong version tag.", nil)
		return 0, false
	}
	return v, true
}

// queryInt reads a positive int query parameter with a default.
func queryInt(r *http.Request, name string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil && v > 0 {
		return v
	}
	return def
}

// queryPage reads a page number; absurd values fall back to page 1.
func queryPage(r *http.Request) int {
	if v, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && v > 0 && v <= legacycontract.MaxListPage {
		return v
	}
	return 1
}

// scoped resolves the {ws} path segment into its workspace (a JSON 404 on
// a miss) and calls fn with it.
func (h *handler) scoped(fn func(http.ResponseWriter, *http.Request, *legacycontract.Workspace)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.workspaceRefBySlugRead(r, r.PathValue("ws"))
		if err != nil {
			h.storeError(w, err)
			return
		}
		fn(w, r, ws)
	}
}

// requireScope replies 404 when the resource belongs to another
// workspace — the API's slug-mismatch contract (no redirect like HTML).
func (h *handler) requireScope(w http.ResponseWriter, ws *legacycontract.Workspace, realWSID int64) bool {
	if realWSID != ws.ID {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return false
	}
	return true
}

// storeError maps store sentinel errors to HTTP statuses.
func (h *handler) storeError(w http.ResponseWriter, err error) {
	switch {
	case isNotFound(err):
		writeError(w, http.StatusNotFound, "Not found.", nil)
	case isEither(err, actions.ErrVersionConflict, legacycontract.ErrVersionConflict):
		writeError(w, http.StatusPreconditionFailed, "Version conflict.", nil)
	case isEither(err, actions.ErrDuplicateSlug, legacycontract.ErrDuplicateSlug):
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"slug": "This slug is already taken."})
	case isEither(err, actions.ErrLastWorkspace, legacycontract.ErrLastWorkspace):
		writeError(w, http.StatusUnprocessableEntity, "The last remaining workspace cannot be deleted.", nil)
	case isEither(err, actions.ErrInvalidCategory, legacycontract.ErrInvalidCategory):
		writeError(w, http.StatusUnprocessableEntity, "Unknown discussion category.", map[string]string{"category": "Unknown category."})
	case isEither(err, actions.ErrInvalidThread, legacycontract.ErrInvalidThread):
		writeError(w, http.StatusUnprocessableEntity, "Replies can only be added to a thread of this discussion.", map[string]string{"thread_id": "Invalid reply target."})
	case isEither(err, actions.ErrNotAnswerable, legacycontract.ErrNotAnswerable):
		writeError(w, http.StatusUnprocessableEntity, "This thread cannot be marked as the answer.", nil)
	case isEither(err, actions.ErrInvalidHideReason, legacycontract.ErrInvalidHideReason):
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", hideReasonField())
	default:
		writeError(w, http.StatusInternalServerError, "Internal server error.", nil)
	}
}

// fields converts legacycontract.FieldErrors into the wire map (nil-safe).
func fields(fe legacycontract.FieldErrors) map[string]string {
	if len(fe) == 0 {
		return nil
	}
	m := make(map[string]string, len(fe))
	for k, v := range fe {
		m[k] = v.Message
	}
	return m
}
