// Package issuecommenthides owns issue comment visibility transitions.
package issuecommenthides

import (
	"errors"
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	return setHidden(r, true)
}

func Destroy(r *lweb.Request) *lweb.Response {
	return setHidden(r, false)
}

func setHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := issueload.LoadComment(r)
	if err != nil {
		return workspace.Error(err)
	}
	reason := ""
	if hide {
		var form struct {
			Reason string `json:"reason"`
		}
		if err := r.BindInto(&form); err != nil {
			return lweb.Fail(err)
		}
		reason = form.Reason
		if !moderation.ValidHideReason(reason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", nil)
		}
	}
	if err := actions.SetCommentHidden(r, page.Issue.ID, page.Comment.ID, reason); err != nil {
		if errors.Is(err, actions.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace.Slug, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	anchor := fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	comment, err := issueload.CommentInIssue(r, page.Issue.ID, page.Comment.ID)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", viewdata.Dict("C", comment, "Workspace", page.Workspace)).Fragment("issue_comment")
}
