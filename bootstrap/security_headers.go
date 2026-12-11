package bootstrap

import (
	"crypto/rand"

	"go.laravel.com/vite"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/securityheaders"
)

// securityHeaders applies the same policy as the legacy application to routes
// served by Laravel. Fallback responses also pass through the legacy standard
// middleware; setting the headers here keeps migrated routes covered without
// depending on response-body buffering.
func securityHeaders(r *lweb.Request, next lweb.Next) *lweb.Response {
	hotURL, hot := vite.From(r.Context()).HotURL()
	nonce := ""
	if hot {
		nonce = rand.Text()
		r = r.WithContext(vite.WithCSPNonce(r.Context(), nonce))
	}

	res := next(r)
	if hot {
		securityheaders.ApplyViteDev(res.Header, nonce, hotURL)
	} else {
		securityheaders.Apply(res.Header)
	}

	return res
}
