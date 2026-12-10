// Package crossorigin provides the shared browser POST origin check used by
// stateless Laravel endpoints that intentionally do not use session CSRF.
package crossorigin

import (
	"net/http"

	lweb "go.laravel.com/web"
)

func Only(r *lweb.Request, next lweb.Next) *lweb.Response {
	if err := http.NewCrossOriginProtection().Check(r.Request); err != nil {
		return lweb.Abort(http.StatusForbidden)
	}
	return next(r)
}
