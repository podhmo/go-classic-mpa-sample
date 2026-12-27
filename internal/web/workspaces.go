// Workspace routing: every issue/discussion URL lives under
// /w/{slug}/..., plus the workspace management pages (/workspaces, new,
// delete) and the redirects that keep pre-workspace /issues and
// /discussions URLs working. Design: docs/sketch/ja/workspaces.md.
//
//declscope:namespace workspace

package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// home redirects the bare root to the default workspace's issue list —
// or, when 'default' was deleted, the first workspace's; an entirely
// workspace-less tracker goes to the management page instead.
func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	ws, err := h.defaultWorkspace(r)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	if ws == nil {
		http.Redirect(w, r, "/workspaces", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/w/"+ws.Slug+"/issues", http.StatusFound)
}

// defaultWorkspace returns 'default' when present, else the first
// workspace by slug, else nil.
func (h *handler) defaultWorkspace(r *http.Request) (*store.Workspace, error) {
	ws, err := h.workspaces.WorkspaceRefBySlug(r.Context(), store.DefaultWorkspaceSlug)
	if err == nil {
		return ws, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	list, err := h.workspaces.ListWorkspaces(r.Context())
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0], nil
}

// navWorkspace returns the default workspace for nav links only — pulls
// pages are workspace-independent but the header's Issues/Discussions
// links still need a slug to point at.
//
//declscope:shared
func (h *handler) navWorkspace(r *http.Request) *store.Workspace {
	wss, err := h.workspaces.ListWorkspaces(r.Context())
	if err != nil || len(wss) == 0 {
		return nil
	}
	for _, ws := range wss {
		if ws.Slug == store.DefaultWorkspaceSlug {
			return ws
		}
	}
	return wss[0]
}

// legacyCollection redirects /issues and /discussions (the workspace-less
// collection URLs) to the same collection in the default workspace.
// GET/HEAD get a 302; other methods a 307 so a POST keeps its method and
// body and lands on the canonical handler, which still PRGs afterwards.
func (h *handler) legacyCollection(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.defaultWorkspace(r)
		if err != nil {
			h.internalError(w, r, err)
			return
		}
		if ws == nil {
			h.notFound(w, r)
			return
		}
		h.legacyRedirect(w, r, "/w/"+ws.Slug+"/"+kind)
	}
}

// legacySub redirects /issues/{rest...} and /discussions/{rest...}: the
// "new" collection member goes to the default workspace, everything else
// carries {id} and goes to that resource's real workspace.
func (h *handler) legacySub(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rest := r.PathValue("rest")
		first, _, _ := strings.Cut(rest, "/")
		var slug string
		switch {
		case first == "" || first == "new":
			ws, err := h.defaultWorkspace(r)
			if err != nil {
				h.internalError(w, r, err)
				return
			}
			if ws == nil {
				h.notFound(w, r)
				return
			}
			slug = ws.Slug
		default:
			id, err := strconv.ParseInt(first, 10, 64)
			if err != nil || id < 1 {
				h.notFound(w, r)
				return
			}
			ws, err := h.resourceWorkspace(r, kind, id)
			if err != nil {
				h.workspaceError(w, r, err)
				return
			}
			slug = ws.Slug
		}
		h.legacyRedirect(w, r, "/w/"+slug+"/"+kind+"/"+rest)
	}
}

// resourceWorkspace resolves the workspace of issue/discussion id.
func (h *handler) resourceWorkspace(r *http.Request, kind string, id int64) (*store.Workspace, error) {
	var wsID int64
	if kind == "issues" {
		i, err := h.resources.GetIssue(r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = i.WorkspaceID
	} else {
		d, err := h.resources.GetDiscussion(r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = d.WorkspaceID
	}
	return h.workspaces.WorkspaceByID(r.Context(), wsID)
}

func (h *handler) legacyRedirect(w http.ResponseWriter, r *http.Request, target string) {
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	code := http.StatusFound
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusTemporaryRedirect
	}
	http.Redirect(w, r, target, code)
}

// ---- management pages ----

// workspaceListPage is the view model for GET /workspaces.
//
//declscope:shared
type workspaceListPage struct {
	Title      string
	Workspaces []*store.Workspace
	Workspace  *store.Workspace // nav scope: the default workspace
	Section    string
	User       *store.User
}

// workspaceFormPage is the view model for the new-workspace form.
//
//declscope:shared
type workspaceFormPage struct {
	Title       string
	Heading     string
	Action      string
	SubmitLabel string
	Input       store.WorkspaceInput
	Errors      workspaceFormErrors
	Workspace   *store.Workspace
	Section     string
	User        *store.User
}

// workspaceFormErrors carries per-field validation messages.
//
//declscope:shared
type workspaceFormErrors struct {
	Slug        string
	Name        string
	Description string
}

func (e workspaceFormErrors) any() bool {
	return e.Slug != "" || e.Name != "" || e.Description != ""
}

// workspaceDeletePage is the view model for the delete confirmation page.
//
//declscope:shared
type workspaceDeletePage struct {
	Title     string
	Workspace *store.Workspace
	Section   string
	User      *store.User
}

// listWorkspaces renders GET /workspaces — the management index.
func (h *handler) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	wss, err := h.workspaces.ListWorkspaces(r.Context())
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	var nav *store.Workspace
	for _, ws := range wss {
		if ws.Slug == store.DefaultWorkspaceSlug {
			nav = ws
		}
	}
	if nav == nil && len(wss) > 0 {
		nav = wss[0]
	}
	h.r.renderWorkspaceList(w, http.StatusOK, workspaceListPage{
		Title:      msgFor(r).WorkspacesTitle,
		Workspaces: wss,
		Workspace:  nav,
		Section:    "workspaces",
		User:       userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// newWorkspace renders the empty create form.
func (h *handler) newWorkspace(w http.ResponseWriter, r *http.Request) {
	h.r.renderWorkspaceForm(w, http.StatusOK, workspaceFormPage{
		Title:       msgFor(r).NewWorkspace,
		Heading:     msgFor(r).NewWorkspace,
		Action:      "/workspaces",
		SubmitLabel: msgFor(r).CreateWorkspace,
		Section:     "workspaces",
		User:        userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// createWorkspace validates POST /workspaces and redirects to the new
// workspace's issue list.
func (h *handler) createWorkspace(w http.ResponseWriter, r *http.Request) {
	if !h.parseForm(w, r) {
		return
	}
	in, errs := validateWorkspaceInput(r)
	if errs.any() {
		h.renderWorkspaceFormError(w, r, in, errs)
		return
	}
	if _, err := h.workspaces.CreateWorkspace(r.Context(), in); err != nil {
		if errors.Is(err, store.ErrDuplicateSlug) {
			errs.Slug = msgFor(r).ErrSlugTaken
			h.renderWorkspaceFormError(w, r, in, errs)
			return
		}
		h.internalError(w, r, err)
		return
	}
	http.Redirect(w, r, "/w/"+in.Slug+"/issues", http.StatusSeeOther)
}

// confirmDeleteWorkspace renders the delete confirmation page.
func (h *handler) confirmDeleteWorkspace(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.r.renderWorkspaceDelete(w, http.StatusOK, workspaceDeletePage{
		Title:     fmt.Sprintf(msgFor(r).DeleteWorkspace, ws.Slug),
		Workspace: ws,
		Section:   "workspaces",
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// deleteWorkspace performs the deletion — contents included — and returns
// to the workspace index. The last remaining workspace refuses.
func (h *handler) deleteWorkspace(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	if !h.parseForm(w, r) {
		return
	}
	if err := h.workspaces.DeleteWorkspace(r.Context(), ws.Slug); err != nil {
		switch {
		case errors.Is(err, store.ErrLastWorkspace):
			h.renderError(w, r, http.StatusUnprocessableEntity, msgFor(r).ErrDeleteLastWsH,
				msgFor(r).ErrDeleteLastWsM)
		default:
			h.workspaceError(w, r, err)
		}
		return
	}
	http.Redirect(w, r, "/workspaces", http.StatusSeeOther)
}

func (h *handler) renderWorkspaceFormError(w http.ResponseWriter, r *http.Request, in store.WorkspaceInput, errs workspaceFormErrors) {
	h.r.renderWorkspaceForm(w, http.StatusUnprocessableEntity, workspaceFormPage{
		Title:       msgFor(r).NewWorkspace,
		Heading:     msgFor(r).NewWorkspace,
		Action:      "/workspaces",
		SubmitLabel: msgFor(r).CreateWorkspace,
		Input:       in,
		Errors:      errs,
		Section:     "workspaces",
		User:        userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// validateWorkspaceInput extracts and validates the workspace form fields.
func validateWorkspaceInput(r *http.Request) (store.WorkspaceInput, workspaceFormErrors) {
	in := store.WorkspaceInput{
		Slug:        strings.TrimSpace(r.PostFormValue("slug")),
		Name:        strings.TrimSpace(r.PostFormValue("name")),
		Description: strings.TrimSpace(r.PostFormValue("description")),
	}
	fe := store.ValidateWorkspaceInput(in)
	lang := localeFromContext(r.Context())
	return in, workspaceFormErrors{Slug: fieldErrText(lang, "slug", fe["slug"]), Name: fieldErrText(lang, "name", fe["name"]), Description: fieldErrText(lang, "description", fe["description"])}
}

// registerWorkspaceRoutes owns this feature's route registration. New assembles feature
// registration entrypoints without knowing each handler method.
//
//declscope:shared
func (h *handler) registerWorkspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.home)
	// Workspace management (docs/sketch/ja/workspaces.md).
	mux.HandleFunc("GET /workspaces", h.listWorkspaces)
	mux.HandleFunc("GET /workspaces/new", h.newWorkspace)
	mux.HandleFunc("POST /workspaces", h.createWorkspace)
	mux.HandleFunc("GET /w/{ws}/delete", h.scopedWorkspaceOnly(h.confirmDeleteWorkspace, true))
	mux.HandleFunc("POST /w/{ws}/delete", h.scopedWorkspaceOnly(h.deleteWorkspace, false))
	// Legacy workspace-less URLs redirect into a workspace: collections
	// land in the default workspace, {id} paths in the resource's real
	// one (GET/HEAD → 302, other methods → 307 keeps method and body). They must be
	// method-scoped like the 404 catch-alls below: a method-less
	// "/issues/{rest...}" would conflict with "GET /" (more general path,
	// fewer methods). GET covers HEAD; other verbs get the mux's 405.
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		mux.HandleFunc(m+" /issues", h.legacyCollection("issues"))
		mux.HandleFunc(m+" /issues/{rest...}", h.legacySub("issues"))
		mux.HandleFunc(m+" /discussions", h.legacyCollection("discussions"))
		mux.HandleFunc(m+" /discussions/{rest...}", h.legacySub("discussions"))
	}
}
