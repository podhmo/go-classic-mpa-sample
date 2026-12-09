package laravelapp

import (
	"mime"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// Preview renders markdown fragments for the client-side Write/Preview tabs.
// The endpoint is shared by migrated and legacy pages, so it stays stateless:
// no Laravel session or CSRF token is required, while the same stdlib
// cross-origin check as the legacy application still rejects browser posts
// from other sites.
type Preview struct {
	store workspaceStore
}

func crossOriginOnly(r *lweb.Request, next lweb.Next) *lweb.Response {
	if err := http.NewCrossOriginProtection().Check(r.Request); err != nil {
		return lweb.Abort(http.StatusForbidden)
	}
	return next(r)
}

func (h *Preview) workspace(r *lweb.Request) (*store.Workspace, error) {
	if slug := r.PathValue("workspace"); slug != "" {
		return h.store.WorkspaceRefBySlug(r, slug)
	}
	workspaces, err := h.store.ListWorkspaces(r)
	if err != nil || len(workspaces) == 0 {
		return nil, nil
	}
	return workspaces[0], nil
}

func (h *Preview) Store(r *lweb.Request) *lweb.Response {
	ws, err := h.workspace(r)
	if err != nil {
		return workspaceError(err)
	}

	// Parse the raw form again instead of using Laravel's transformed input:
	// markdown whitespace is significant (for example four leading spaces are
	// a code block), while the global TrimStrings middleware is right for the
	// persisted create/edit forms but not for this render-only preview.
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		err = r.ParseMultipartForm(legacyweb.MaxFormBytes)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.HTML(`<div class="markdown-body">` + string(legacyweb.RenderMarkdownForWorkspace(ws, r.PostFormValue("body"))) + `</div>`)
}
