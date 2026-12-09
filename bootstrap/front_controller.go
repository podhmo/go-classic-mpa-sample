package bootstrap

import (
	"log"
	"net/http"
	"strings"
	"time"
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
