// Package pullstatus owns pull close/reopen transitions.
package pullstatus

import (
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
)

func Store(r *lweb.Request) *lweb.Response {
	svc := services.From(r)
	pr, err := pullload.PullFromRoute(r)
	if err != nil {
		return pullerror.Error(err)
	}

	switch r.PostFormValue("status") {
	case "closed":
		if !pr.Open() {
			return apperror.Failure(http.StatusConflict, "ErrPRTransitionH", "ErrCloseOnlyM", nil)
		}
		if err := actions.ClosePull(r, svc.Pulls, pr); err != nil {
			return pullerror.Error(err)
		}
	case "open":
		if err := actions.ReopenPull(r, pr.ID); err != nil {
			return pullerror.Error(err)
		}
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownStatus", nil)
	}
	detailURL, err := routepath.Path(r, "pulls.show", "id", pr.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}
