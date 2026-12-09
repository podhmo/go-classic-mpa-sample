// Package pullcommenthides owns pull comment visibility transitions.
package pullcommenthides

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
)

type fragmentData struct {
	C         *models.PullComment
	PR        *models.PullRequest
	Workspace *models.Workspace
}

func Store(r *lweb.Request) *lweb.Response {
	return setHidden(r, true)
}

func Destroy(r *lweb.Request) *lweb.Response {
	return setHidden(r, false)
}

func setHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := pullload.LoadComment(r)
	if err != nil {
		return pullerror.Error(err)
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
	if err := actions.SetPRCommentHidden(r, page.PR.ID, page.Comment.ID, reason); err != nil {
		if errors.Is(err, actions.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return pullerror.Error(err)
	}
	detailURL, err := routepath.Path(r, "pulls.show", "id", page.PR.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	anchor := fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	comments, err := pullload.ListComments(r, page.PR.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	for _, comment := range comments {
		if comment.ID == page.Comment.ID {
			return lweb.View("pulls.show", fragmentData{
				C:         comment,
				PR:        page.PR,
				Workspace: page.Workspace,
			}).Fragment("pr_comment")
		}
	}
	return pullerror.Error(sql.ErrNoRows)
}
