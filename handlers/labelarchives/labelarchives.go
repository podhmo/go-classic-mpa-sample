// Package labelarchives owns archive/restore transitions for labels.
package labelarchives

import (
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	ws, err := st.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspace.Error(err)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return workspace.Error(store.ErrNotFound)
	}
	label, err := model.Find[models.Label](r, id)
	if db.IsNotFound(err) {
		return workspace.Error(store.ErrNotFound)
	}
	if err != nil {
		return workspace.Error(err)
	}
	workspaceID := int64(0)
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	if workspaceID != 0 && workspaceID != ws.ID {
		return workspace.Error(store.ErrNotFound)
	}

	var archived bool
	switch r.FormValue("archived") {
	case "1":
		archived = true
	case "0":
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrArchivedValue", nil)
	}
	if err := actions.ArchiveLabel(r, label.ID, archived); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/w/%s/labels", ws.Slug)).WithStatus(http.StatusSeeOther)
}
