package bootstrap

import (
	"log"
	"net/http"
	"strings"
	"time"

	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/resources"
)

// PreserveLegacyTrailingSlash routes trailing-slash requests directly to the
// legacy handler. Laravel's kernel normalizes those paths before routing,
// while the legacy ServeMux treats them as distinct (usually 404).
func PreserveLegacyTrailingSlash(app, legacy http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			legacy.ServeHTTP(w, r)
			return
		}

		app.ServeHTTP(w, r)
	})
}

// MountStatic routes exact public asset paths to the resources package before
// the legacy browser fallback. The fallback itself no longer owns assets.
func MountStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if resources.IsStaticPath(r.URL.Path) {
			h := w.Header()
			legacyweb.ApplySecurityHeaders(h)
			h.Add("Vary", "Sec-Fetch-Site")
			h.Add("Vary", "Origin")
			h.Add("Vary", "Accept-Language")
			resources.StaticHandler().ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// MountAPI routes the JSON compatibility surface to its own owner before the
// legacy browser fallback. Keeping this outside internal/web lets NewFallback
// shrink to the styled browser 404.
func MountAPI(legacy, apiHandler http.Handler, enabled bool) http.Handler {
	if !enabled || apiHandler == nil {
		return legacy
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1" || strings.HasPrefix(r.URL.Path, "/api/v1/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		legacy.ServeHTTP(w, r)
	})
}

// LiftEventStreamWriteDeadline removes the server-wide write deadline from
// event-stream routes before either front controller starts the response.
// Laravel writes SSE bodies after its handler returns, so unlike the legacy
// stream handlers it has no hook that can lift the deadline itself.
func LiftEventStreamWriteDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") {
			if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
				log.Printf("laravelapp: sse %s: cannot lift write deadline: %v", r.URL.Path, err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// FrontController composes the outer compatibility wrappers shared by the
// server binary and integration tests.
func FrontController(app, legacy http.Handler) http.Handler {
	return LiftEventStreamWriteDeadline(PreserveLegacyTrailingSlash(app, legacy))
}
