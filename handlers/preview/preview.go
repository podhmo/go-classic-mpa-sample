// Package preview renders markdown fragments for the client-side
// Write/Preview tabs.
package preview

import (
	"context"
	"mime"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type WorkspaceStore interface {
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
}

// Handlers owns the stateless markdown preview endpoint. It intentionally
// does not use Laravel session CSRF; routes still apply the same stdlib
// cross-origin check as the legacy application.
type Handlers struct {
	store WorkspaceStore
}

func New(store WorkspaceStore) *Handlers {
	return &Handlers{store: store}
}

func (h *Handlers) workspace(r *lweb.Request) (*store.Workspace, error) {
	if slug := r.PathValue("workspace"); slug != "" {
		return h.store.WorkspaceRefBySlug(r, slug)
	}
	workspaces, err := h.store.ListWorkspaces(r)
	if err != nil || len(workspaces) == 0 {
		return nil, nil
	}
	return workspaces[0], nil
}

func (h *Handlers) Store(r *lweb.Request) *lweb.Response {
	ws, err := h.workspace(r)
	if err != nil {
		return workspace.Error(err)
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
