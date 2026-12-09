// Package pullstatus owns pull close/reopen transitions.
package pullstatus

import (
	"fmt"
	"net/http"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

func Store(r *lweb.Request) *lweb.Response {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return lweb.Abort(http.StatusNotFound)
	}
	svc := services.From(r)
	pr, err := pullload.PullByID(r, id)
	if err != nil {
		return pullerror.Error(err)
	}

	switch r.PostFormValue("status") {
	case "closed":
		if !pr.Open() {
			return apperror.Failure(http.StatusConflict, "ErrPRTransitionH", "ErrCloseOnlyM", nil)
		}
		if err := actions.ClosePull(r, svc.Store, svc.Pulls, pr); err != nil {
			return pullerror.Error(err)
		}
	case "open":
		if err := svc.Store.ReopenPullRequest(r, pr.ID); err != nil {
			return pullerror.Error(err)
		}
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownStatus", nil)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}
