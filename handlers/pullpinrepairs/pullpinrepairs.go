// Package pullpinrepairs owns idempotent repair of protective pull pins.
package pullpinrepairs

import (
	"errors"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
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
	if _, err := actions.RepairPullPin(r, svc.Pulls, pr); err != nil {
		if errors.Is(err, actions.ErrPinUnrepairable) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinUnrepairable", nil)
		}
		if errors.Is(err, gitrepo.ErrConcurrentUpdate) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinConflict", err)
		}
		return pullerror.Error(err)
	}
	detailURL, err := routepath.Path(r, "pulls.show", "id", pr.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}
