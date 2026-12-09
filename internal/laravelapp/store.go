package laravelapp

import (
	"github.com/podhmo/go-classic-mpa-sample/handlers/auth"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussions"
	"github.com/podhmo/go-classic-mpa-sample/handlers/issues"
	"github.com/podhmo/go-classic-mpa-sample/handlers/labels"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pulls"
	"github.com/podhmo/go-classic-mpa-sample/handlers/workspaces"
)

// AppStore is the narrow persistence surface shared by all migrated Laravel
// slices. It still aliases the legacy store; no Laravel ORM/schema ownership
// is implied.
type AppStore interface {
	workspaces.Persistence
	auth.Store
	labels.Persistence
	issues.Persistence
	discussions.Persistence
	pulls.Persistence
}

// PullRepo is a transitional alias while bootstrap and cmd wiring still use
// internal/laravelapp as the composition boundary.
type PullRepo = pulls.PullRepo
