// Package pullfeature guards browser pull-request routes when the optional
// git repository service is not mounted.
package pullfeature

import (
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/services"
)

func Enabled(r *lweb.Request, next lweb.Next) *lweb.Response {
	if services.From(r).Pulls == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	return next(r)
}
