package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// scoped resolves the {ws} path segment into its workspace and calls fn.
// An unknown slug is a plain 404 — the segment is part of the canonical
// address, not a redirect hint.
//
//declscope:shared
func (h *handler) scoped(fn func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore)) http.HandlerFunc {
	return h.scopedWorkspace(fn, false)
}

// scopedWorkspaceOnly is for routes that need the resolved workspace but no
// workspace resources (workspace administration, markdown preview).
//
//declscope:shared
func (h *handler) scopedWorkspaceOnly(fn func(http.ResponseWriter, *http.Request, *store.Workspace), withCounts bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, ok := h.resolveWorkspace(w, r, withCounts)
		if !ok {
			return
		}
		fn(w, r, ws)
	}
}

func (h *handler) scopedWorkspace(fn func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore), withCounts bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, ok := h.resolveWorkspace(w, r, withCounts)
		if !ok {
			return
		}
		fn(w, r, ws, h.workspaceStore(ws))
	}
}

func (h *handler) resolveWorkspace(w http.ResponseWriter, r *http.Request, withCounts bool) (*store.Workspace, bool) {
	var ws *store.Workspace
	var err error
	if withCounts {
		ws, err = h.workspaces.WorkspaceBySlug(r.Context(), r.PathValue("ws"))
	} else {
		ws, err = h.workspaces.WorkspaceRefBySlug(r.Context(), r.PathValue("ws"))
	}
	if err != nil {
		h.workspaceError(w, r, err)
		return nil, false
	}
	return ws, true
}

//declscope:shared
func (h *handler) scopedIssues(fn func(http.ResponseWriter, *http.Request, *store.Workspace, issueWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedIssueComments(fn func(http.ResponseWriter, *http.Request, *store.Workspace, issueCommentWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedIssueDetail(fn func(http.ResponseWriter, *http.Request, *store.Workspace, issueDetailStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedLabels(fn func(http.ResponseWriter, *http.Request, *store.Workspace, labelStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedDiscussions(fn func(http.ResponseWriter, *http.Request, *store.Workspace, discussionWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedDiscussionThreads(fn func(http.ResponseWriter, *http.Request, *store.Workspace, discussionThreadWorkspaceStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

//declscope:shared
func (h *handler) scopedDiscussionDetail(fn func(http.ResponseWriter, *http.Request, *store.Workspace, discussionDetailStore)) http.HandlerFunc {
	return h.scoped(func(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st WorkspaceStore) {
		fn(w, r, ws, st)
	})
}

// redirectWorkspaceMismatch performs the HTML-only canonical redirect for
// a scoped-store miss that names an existing resource in another
// workspace. Non-GET methods stay a plain 404, so the caller's normal
// ErrNotFound mapping handles them.
//
//declscope:shared
func (h *handler) redirectWorkspaceMismatch(w http.ResponseWriter, r *http.Request, ws *store.Workspace, err error) bool {
	realWSID, ok := store.WorkspaceMismatch(err)
	if !ok || realWSID == ws.ID || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	real, lookupErr := h.workspaces.WorkspaceByID(r.Context(), realWSID)
	if lookupErr != nil {
		h.internalError(w, r, lookupErr)
		return true
	}
	http.Redirect(w, r, rebasePath(r, "/w/"+real.Slug), http.StatusFound)
	return true
}

// rebasePath returns the request path with its /w/{old}/ prefix replaced,
// preserving the query string.
func rebasePath(r *http.Request, prefix string) string {
	// PathValue("ws") is the segment as routed; the raw path may escape
	// differently, so rebuild from segments rather than string surgery.
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	target := prefix
	if len(parts) > 2 {
		target += "/" + parts[2]
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return target
}

// workspaceError maps store.ErrNotFound to the 404 page.
//
//declscope:shared
func (h *handler) workspaceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	h.internalError(w, r, err)
}
