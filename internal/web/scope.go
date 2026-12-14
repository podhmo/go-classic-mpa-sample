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

// scopedWithCounts is for workspace-management screens that render the
// number of contents being deleted. Ordinary scoped routes use the count-free
// lookup because they never display those totals.
//
//declscope:shared
func (h *handler) scopedWithCounts(fn func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore)) http.HandlerFunc {
	return h.scopedWorkspace(fn, true)
}

func (h *handler) scopedWorkspace(fn func(http.ResponseWriter, *http.Request, *store.Workspace, WorkspaceStore), withCounts bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ws *store.Workspace
		var err error
		if withCounts {
			ws, err = h.store.WorkspaceBySlug(r.Context(), r.PathValue("ws"))
		} else {
			ws, err = h.store.WorkspaceRefBySlug(r.Context(), r.PathValue("ws"))
		}
		if err != nil {
			h.workspaceError(w, r, err)
			return
		}
		fn(w, r, ws, h.workspaceStore(ws))
	}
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
	real, lookupErr := h.store.WorkspaceByID(r.Context(), realWSID)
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
