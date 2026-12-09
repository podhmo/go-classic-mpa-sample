// Package labelarchives owns archive/restore transitions for labels.
package labelarchives

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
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

	form := struct {
		Archived string `json:"archived"`
	}{Archived: r.FormValue("archived")}
	failed, err := validation.Validate(r, &form,
		rule.Field(&form.Archived, rule.Required, rule.In("0", "1")),
	)
	if err != nil {
		return lweb.Fail(err)
	}
	if len(failed) != 0 {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrArchivedValue", nil)
	}
	archived := form.Archived == "1"
	if err := actions.ArchiveLabel(r, label.ID, archived); err != nil {
		return workspace.Error(err)
	}
	labelsURL, err := routepath.Path(r, "labels.index", "workspace", ws.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(labelsURL).WithStatus(http.StatusSeeOther)
}
