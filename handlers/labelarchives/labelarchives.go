// Package labelarchives owns archive/restore transitions for labels.
package labelarchives

import (
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return workspace.Error(err)
	}
	label, err := labelload.FromRouteVisible(r, ws.ID)
	if err != nil {
		return workspace.Error(err)
	}

	var archived bool
	switch r.FormValue("archived") {
	case "1":
		archived = true
	case "0":
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrArchivedValue", nil)
	}
	if err := actions.ArchiveLabel(r, label.ID, archived); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/w/%s/labels", ws.Slug)).WithStatus(http.StatusSeeOther)
}
