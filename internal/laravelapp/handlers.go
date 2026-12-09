package laravelapp

import (
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// Handlers collects the resource handler boundaries registered by the
// Laravel routes. It is a transitional composition type while the handlers
// move from this package into root-level resource packages.
type Handlers struct {
	Compat  *LegacyCompat
	PullsOn bool
}

func NewHandlers(st AppStore, legacy http.Handler, repo PullRepo, hub *events.Hub) Handlers {
	return Handlers{
		Compat:  &LegacyCompat{store: st, legacy: legacy},
		PullsOn: repo != nil,
	}
}
