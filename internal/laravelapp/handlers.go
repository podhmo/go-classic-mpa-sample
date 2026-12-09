package laravelapp

import (
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/handlers/auth"
	"github.com/podhmo/go-classic-mpa-sample/handlers/labels"
	"github.com/podhmo/go-classic-mpa-sample/handlers/preview"
	"github.com/podhmo/go-classic-mpa-sample/handlers/shell"
	"github.com/podhmo/go-classic-mpa-sample/handlers/workspaces"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// Handlers collects the resource handler boundaries registered by the
// Laravel routes. It is a transitional composition type while the handlers
// move from this package into root-level resource packages.
type Handlers struct {
	Workspaces  *workspaces.Handlers
	Labels      *labels.Handlers
	Issues      *Issues
	Discussions *Discussions
	Preview     *preview.Handlers
	Pulls       *Pulls
	Auth        *auth.Handlers
	Shell       *shell.Handlers
	Compat      *LegacyCompat
	PullsOn     bool
}

func NewHandlers(st AppStore, legacy http.Handler, repo PullRepo, hub *events.Hub) Handlers {
	return Handlers{
		Workspaces:  workspaces.New(st, hub),
		Labels:      labels.New(st),
		Issues:      &Issues{store: st, hub: hub},
		Discussions: &Discussions{store: st, hub: hub},
		Preview:     preview.New(st),
		Pulls:       &Pulls{store: st, repo: repo, hub: hub},
		Auth:        auth.New(st),
		Shell:       shell.New(st),
		Compat:      &LegacyCompat{store: st, legacy: legacy},
		PullsOn:     repo != nil,
	}
}
