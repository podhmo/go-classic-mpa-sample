// Package labelarchives owns archive/restore transitions for labels.
package labelarchives

import (
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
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
	labelsURL, err := routepath.Path(r, "labels.index", "workspace", ws.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(labelsURL).WithStatus(http.StatusSeeOther)
}
