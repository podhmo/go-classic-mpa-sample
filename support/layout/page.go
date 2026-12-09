// Package layout carries the shared layout state embedded by server-rendered
// resource pages.
package layout

import (
	"context"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

type Base struct {
	Section    string
	Workspace  *store.Workspace
	Workspaces []*store.Workspace
	User       *store.User
}

type UserStore interface {
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
}

func Resolve(r *lweb.Request, st UserStore) (Base, error) {
	user, err := legacyweb.ResolveSessionUser(r, st, r.Request)
	if err != nil {
		return Base{}, err
	}
	return Base{User: user}, nil
}
