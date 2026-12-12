// Package issuestatus owns issue open/close transitions as a sub-resource.
package issuestatus

import (
	"errors"
	"net/http"

	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	page, err := issueload.Load(r)
	if err != nil {
		return workspace.Error(err)
	}
	var form struct {
		Status string `json:"status"`
		Cause  string `json:"cause"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Status, rule.Required, rule.In(models.IssueStatusOpen, models.IssueStatusClosed)),
		rule.Field(&form.Cause, rule.Max(128)),
	); err != nil {
		var inputErr *lweb.InputError
		if errors.As(err, &inputErr) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrStatusValue", nil)
		}
		return lweb.Fail(err)
	}
	if err := actions.SetIssueStatusWithCause(r, page.Issue.ID, form.Status, form.Cause); err != nil {
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	if !partial.Wants(r) {
		res := lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
		if inertiaexp.IsVisit(r) {
			key := "AnnounceIssueReopened"
			if form.Status == models.IssueStatusClosed {
				key = "AnnounceIssueClosed"
			}
			lang := i18n.StateFrom(r.Context()).Lang
			inertiaexp.FlashNotice(res, uimessages.MessageText(lang, key))
		}
		return res
	}

	issue, err := issueload.IssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", viewdata.Dict("Issue", issue, "Workspace", page.Workspace)).Fragment("issue_article")
}
