package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
)

// API mounts the frozen /api/v1 compatibility surface as standard handlers.
// The stdlib adapter keeps the wire contract that Laravel's routing cannot
// own directly: exact error envelopes, method-specific 405 responses, and
// request bodies that are not parsed before the compatibility handler reads
// them. The wildcard covers the versioned subtree while "/" covers the exact
// prefix itself.
func API(handler http.Handler) func(route *routing.Router, cfg *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		route.Handle("/", handler)
		route.Handle("/{path...}", handler)
	}
}
