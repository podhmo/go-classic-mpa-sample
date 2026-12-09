// Package issuestatus owns issue open/close transitions as a sub-resource.
package issuestatus

import (
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := issueload.Load(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	var form struct {
		Status string `json:"status"`
	}
	if err := r.BindInto(&form); err != nil {
		return lweb.Fail(err)
	}
	if form.Status != store.StatusOpen && form.Status != store.StatusClosed {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrStatusValue", nil)
	}
	if err := actions.SetIssueStatus(r, page.Issue.ID, form.Status); err != nil {
		return workspace.Error(err)
	}
	detailURL := fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
	}

	issue, err := issueload.IssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", viewdata.Dict("Issue", issue, "Workspace", page.Workspace)).Fragment("issue_article")
}
