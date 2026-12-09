// Package layout carries the shared layout state embedded by server-rendered
// resource pages.
package layout

import (
	"context"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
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
	if current := models.CurrentUser(r); current != nil {
		return Base{User: &store.User{ID: current.ID, Name: current.Name, CreatedAt: current.CreatedAt}}, nil
	}
	user, err := legacyweb.ResolveSessionUser(r, st, r.Request)
	if err != nil {
		return Base{}, err
	}
	return Base{User: user}, nil
}
