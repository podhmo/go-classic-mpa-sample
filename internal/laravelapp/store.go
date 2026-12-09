package laravelapp

import (
	"github.com/podhmo/go-classic-mpa-sample/handlers/auth"
	"github.com/podhmo/go-classic-mpa-sample/handlers/labels"
	"github.com/podhmo/go-classic-mpa-sample/handlers/workspaces"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
)

// workspaceStore is kept as a transitional alias while the larger resources
// still share the workspace lookup surface.
type workspaceStore = workspaces.Store

// workspacePage is kept as a transitional alias for the shared layout state
// while resource packages move out of internal/laravelapp.
type workspacePage = layout.Base

// AppStore is the narrow persistence surface shared by all migrated Laravel
// slices. It still aliases the legacy store; no Laravel ORM/schema ownership
// is implied.
type AppStore interface {
	auth.Store
	labels.Store
	issueStore
	discussionStore
	pullStore
}
