package laravelapp

import (
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// Handlers collects the resource handler boundaries registered by the
// Laravel routes. It is a transitional composition type while the handlers
// move from this package into root-level resource packages.
type Handlers struct {
	Workspaces  *Workspaces
	Labels      *Labels
	Issues      *Issues
	Discussions *Discussions
	Preview     *Preview
	Pulls       *Pulls
	Auth        *Auth
	Shell       *Shell
	Compat      *LegacyCompat
	PullsOn     bool
}

func NewHandlers(st AppStore, legacy http.Handler, repo PullRepo, hub *events.Hub) Handlers {
	return Handlers{
		Workspaces:  &Workspaces{store: st, hub: hub},
		Labels:      &Labels{store: st},
		Issues:      &Issues{store: st, hub: hub},
		Discussions: &Discussions{store: st, hub: hub},
		Preview:     &Preview{store: st},
		Pulls:       &Pulls{store: st, repo: repo, hub: hub},
		Auth:        &Auth{store: st},
		Shell:       &Shell{store: st},
		Compat:      &LegacyCompat{store: st, legacy: legacy},
		PullsOn:     repo != nil,
	}
}
