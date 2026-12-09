package bootstrap

import (
	lweb "go.laravel.com/web"

	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// securityHeaders applies the same policy as the legacy application to routes
// served by Laravel. Fallback responses also pass through the legacy standard
// middleware; setting the headers here keeps migrated routes covered without
// depending on response-body buffering.
func securityHeaders(r *lweb.Request, next lweb.Next) *lweb.Response {
	res := next(r)
	legacyweb.ApplySecurityHeaders(res.Header)

	return res
}
