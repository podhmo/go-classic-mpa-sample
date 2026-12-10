package bootstrap

import (
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/securityheaders"
)

// securityHeaders applies the same policy as the legacy application to routes
// served by Laravel. Fallback responses also pass through the legacy standard
// middleware; setting the headers here keeps migrated routes covered without
// depending on response-body buffering.
func securityHeaders(r *lweb.Request, next lweb.Next) *lweb.Response {
	res := next(r)
	securityheaders.Apply(res.Header)

	return res
}
