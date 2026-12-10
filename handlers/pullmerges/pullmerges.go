// Package pullmerges owns the merge confirmation and merge action for pulls.
package pullmerges

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type mergePage struct {
	layout.Base
	PR    *models.PullRequest
	Check *gitrepo.MergeCheck
	Error string
}

func page(r *lweb.Request) (mergePage, error) {
	detail, err := pullload.Load(r)
	if err != nil {
		return mergePage{}, err
	}
	return mergePage{Base: detail.Base, PR: detail.PR}, nil
}

func mergeCheck(r *lweb.Request, pr *models.PullRequest) *gitrepo.MergeCheck {
	check, err := services.From(r).Pulls.CheckMerge(r.Context(), pr.BaseRef, pr.HeadRef)
	if err != nil {
		log.Printf("pullmerges: check merge #%d: %v", pr.ID, err)
		return nil
	}
	return check
}

func Create(r *lweb.Request) *lweb.Response {
	page, err := page(r)
	if err != nil {
		return pullerror.Error(err)
	}
	if !page.PR.Open() {
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeOnlyM", nil)
	}
	page.Check = mergeCheck(r, page.PR)
	return lweb.View("pulls.merge", page)
}

func Store(r *lweb.Request) *lweb.Response {
	page, err := page(r)
	if err != nil {
		return pullerror.Error(err)
	}
	pr := page.PR
	if !pr.Open() {
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeOnlyM", nil)
	}
	var form struct {
		Method string `json:"method"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Method, rule.Required, rule.In(string(gitrepo.MethodMerge), string(gitrepo.MethodSquash), string(gitrepo.MethodRebase))),
	); err != nil {
		var inputErr *lweb.InputError
		if errors.As(err, &inputErr) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownMethod", nil)
		}
		return lweb.Fail(err)
	}
	method := gitrepo.MergeMethod(form.Method)
	message := ""
	if method == gitrepo.MethodSquash {
		message = fmt.Sprintf("%s (#%d)", pr.Title, pr.ID)
	}

	svc := services.From(r)
	if _, err := actions.MergePull(r, svc.Pulls, pr, method, message); err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, actions.ErrVersionConflict) || errors.Is(err, actions.ErrInvalidPRTransition) || errors.Is(err, actions.ErrMergeInProgress) || errors.Is(err, actions.ErrDuplicatePR) || errors.Is(err, actions.ErrSameRef) {
			return pullerror.Error(err)
		}
		var conflict *gitrepo.ConflictError
		var dirty *gitrepo.DirtyWorktreeError
		lang := i18n.StateFrom(r.Context()).Lang
		errMsg := ""
		switch {
		case errors.As(err, &conflict):
			errMsg = fmt.Sprintf(uimessages.MessageText(lang, "ErrMergeConflict"), strings.Join(conflict.Files, ", "))
		case errors.As(err, &dirty):
			errMsg = uimessages.MessageText(lang, "ErrDirtyWorktree")
		case errors.Is(err, gitrepo.ErrConcurrentUpdate):
			errMsg = uimessages.MessageText(lang, "ErrBaseMoved")
		default:
			return lweb.Fail(err)
		}
		page.Check = mergeCheck(r, pr)
		page.Error = errMsg
		return lweb.View("pulls.merge", page).WithStatus(http.StatusConflict)
	}

	detailURL, err := routepath.Path(r, "pulls.show", "id", pr.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}
