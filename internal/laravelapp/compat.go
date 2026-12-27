package laravelapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

type defaultWorkspaceStore interface {
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
}

func lookupDefaultWorkspace(ctx context.Context, st defaultWorkspaceStore) (*store.Workspace, error) {
	ws, err := st.WorkspaceRefBySlug(ctx, store.DefaultWorkspaceSlug)
	if err == nil {
		return ws, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	list, err := st.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0], nil
}

type compatStore interface {
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	GetIssue(context.Context, int64) (*store.Issue, error)
	GetDiscussion(context.Context, int64) (*store.Discussion, error)
}

// LegacyCompat owns the workspace-less compatibility redirects inside the
// Laravel router. It uses standard handlers because these routes forward the
// original method and body without inspecting them; normal Laravel handlers
// parse input before running.
type LegacyCompat struct {
	store  compatStore
	legacy http.Handler
}

func (h *LegacyCompat) Collection(kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.defaultWorkspace(r)
		if err != nil || ws == nil {
			h.legacy.ServeHTTP(w, r)
			return
		}
		h.redirect(w, r, "/w/"+ws.Slug+"/"+kind)
	}))
}

func (h *LegacyCompat) Sub(kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := r.PathValue("rest")
		first, _, _ := strings.Cut(rest, "/")

		var slug string
		if first == "" || first == "new" {
			ws, err := h.defaultWorkspace(r)
			if err != nil || ws == nil {
				h.legacy.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		} else {
			id, err := strconv.ParseInt(first, 10, 64)
			if err != nil || id < 1 {
				h.legacy.ServeHTTP(w, r)
				return
			}
			ws, err := h.resourceWorkspace(r, kind, id)
			if err != nil {
				h.legacy.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		}

		h.redirect(w, r, "/w/"+slug+"/"+kind+"/"+rest)
	}))
}

func (h *LegacyCompat) defaultWorkspace(r *http.Request) (*store.Workspace, error) {
	return lookupDefaultWorkspace(r.Context(), h.store)
}

func (h *LegacyCompat) resourceWorkspace(r *http.Request, kind string, id int64) (*store.Workspace, error) {
	var wsID int64
	if kind == "issues" {
		issue, err := h.store.GetIssue(r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = issue.WorkspaceID
	} else {
		discussion, err := h.store.GetDiscussion(r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = discussion.WorkspaceID
	}
	return h.store.WorkspaceByID(r.Context(), wsID)
}

func (h *LegacyCompat) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if resolution := legacyweb.ResolveLocale(r); resolution.RedirectTarget != "" {
		http.SetCookie(w, legacyweb.LangCookie(resolution.Lang))
		http.Redirect(w, r, resolution.RedirectTarget, http.StatusSeeOther)
		return
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	code := http.StatusFound
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusTemporaryRedirect
	}
	http.Redirect(w, r, target, code)
}
