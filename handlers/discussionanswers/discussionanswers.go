// Package discussionanswers owns the answer marker on discussion posts.
package discussionanswers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Store(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := discussionload.Load(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	threadID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || threadID <= 0 {
		return lweb.Abort(http.StatusNotFound)
	}
	var form struct {
		Answer string `json:"answer"`
	}
	if err := r.BindInto(&form); err != nil {
		return lweb.Fail(err)
	}
	var answer bool
	switch form.Answer {
	case "1":
		answer = true
	case "0":
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnswerValue", nil)
	}

	var prevID int64
	if partial.Wants(r) {
		for _, thread := range page.Threads {
			if thread.IsAnswer {
				prevID = thread.ID
			}
		}
	}
	if err := actions.SetThreadAnswer(r, page.Discussion.ID, threadID, answer); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return lweb.Abort(http.StatusNotFound)
		}
		if errors.Is(err, store.ErrNotAnswerable) {
			return apperror.Failure(http.StatusUnprocessableEntity, "ErrAnswerQAH", "ErrAnswerQAM", err)
		}
		return workspace.Error(err)
	}
	detailURL := discussionload.URL(page.Workspace, page.Discussion)
	if !partial.Wants(r) {
		return lweb.Redirect(fmt.Sprintf("%s#thread-%d", detailURL, threadID)).WithStatus(http.StatusSeeOther)
	}

	page, err = discussionload.Load(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	threads := make([]*store.DiscussionThread, 0, 2)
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
