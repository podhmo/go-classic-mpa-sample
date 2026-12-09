// Package preview renders markdown fragments for the client-side
// Write/Preview tabs.
package preview

import (
	"mime"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/markdown"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func workspaceForRequest(r *lweb.Request) (*models.Workspace, error) {
	if slug := r.PathValue("workspace"); slug != "" {
		return workspace.RefBySlug(r, slug)
	}
	workspaces, err := workspace.List(r)
	if err != nil || len(workspaces) == 0 {
		return nil, nil
	}
	return workspaces[0], nil
}

func Store(r *lweb.Request) *lweb.Response {
	ws, err := workspaceForRequest(r)
	if err != nil {
		return workspace.Error(err)
	}

	// Parse the raw form again instead of using Laravel's transformed input:
	// markdown whitespace is significant (for example four leading spaces are
	// a code block), while the global TrimStrings middleware is right for the
	// persisted create/edit forms but not for this render-only preview.
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		err = r.ParseMultipartForm(inputlimits.MaxFormBytes)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		return lweb.Fail(err)
	}

	body := r.PostFormValue("body")
	var rendered string
	if ws == nil {
		rendered = string(markdown.RenderForWorkspaceSlug("", body))
	} else {
		rendered = string(markdown.RenderForWorkspace(r, ws.Slug, body))
	}
	return lweb.HTML(`<div class="markdown-body">` + rendered + `</div>`)
}
