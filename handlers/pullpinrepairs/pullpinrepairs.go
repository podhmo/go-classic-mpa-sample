// Package pullpinrepairs owns idempotent repair of protective pull pins.
package pullpinrepairs

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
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
	if _, err := actions.RepairPullPin(r, svc.Pulls, pr); err != nil {
		if errors.Is(err, actions.ErrPinUnrepairable) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinUnrepairable", nil)
		}
		if errors.Is(err, gitrepo.ErrConcurrentUpdate) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinConflict", err)
		}
		return pullerror.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}
