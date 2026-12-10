// Package discussionanswers owns the answer marker on discussion posts.
package discussionanswers

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	page, err := discussionload.Load(r)
	if err != nil {
		return workspace.Error(err)
	}
	thread, err := model.Related[models.DiscussionThread](page.Discussion, "threads").FromRoute(r, "cid")
	if db.IsNotFound(err) {
		return lweb.Abort(http.StatusNotFound)
	}
	if err != nil {
		return lweb.Fail(err)
	}
	threadID := thread.ID
	var form struct {
		Answer string `json:"answer"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Answer, rule.Required, rule.In("0", "1")),
	); err != nil {
		var inputErr *lweb.InputError
		if errors.As(err, &inputErr) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnswerValue", nil)
		}
		return lweb.Fail(err)
	}
	answer := form.Answer == "1"

	var prevID int64
	if partial.Wants(r) {
		for _, thread := range page.Threads {
			if thread.IsAnswer {
				prevID = thread.ID
			}
		}
	}
	if err := actions.SetThreadAnswer(r, page.Discussion.ID, threadID, answer); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return lweb.Abort(http.StatusNotFound)
		}
		if errors.Is(err, actions.ErrNotAnswerable) {
			return apperror.Failure(http.StatusUnprocessableEntity, "ErrAnswerQAH", "ErrAnswerQAM", err)
		}
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	if !partial.Wants(r) {
		return lweb.Redirect(detailURL).WithFragment(fmt.Sprintf("thread-%d", threadID)).WithStatus(http.StatusSeeOther)
	}

	page, err = discussionload.Load(r)
	if err != nil {
		return workspace.Error(err)
	}
	threads := make([]models.DiscussionThread, 0, 2)
	for _, thread := range page.Threads {
		if thread.ID == threadID || (prevID != 0 && thread.ID == prevID) {
			threads = append(threads, thread)
		}
	}
	if len(threads) == 0 {
		return lweb.Abort(http.StatusNotFound)
	}
	page.Threads = threads
	return lweb.View("discussions.show", page).Fragment("discussion_comment_swap")
}
