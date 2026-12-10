// Package layout carries the shared layout state embedded by server-rendered
// resource pages.
package layout

import (
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

type Base struct {
	Section    string
	Workspace  *models.Workspace
	Workspaces []*models.Workspace
	User       *models.User
}

func Resolve(r *lweb.Request) Base {
	if current := models.CurrentUser(r); current != nil {
		return Base{User: current}
	}
	return Base{}
}
