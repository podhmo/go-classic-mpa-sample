// Package pullmerges owns the merge confirmation and merge action for pulls.
package pullmerges

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type mergePage struct {
	layout.Base
	PR    *store.PullRequest
	Check *gitrepo.MergeCheck
	Error string
}

func page(r *lweb.Request) (mergePage, error) {
	svc := services.From(r)
	base, err := layout.Resolve(r, svc.Store)
	if err != nil {
		return mergePage{}, err
	}
	ws, err := workspace.LookupDefault(r.Context(), svc.Store)
	if err != nil {
		return mergePage{}, err
	}
	base.Workspace = ws
	base.Section = "pulls"

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return mergePage{}, store.ErrNotFound
	}
	pr, err := svc.Store.GetPullRequest(r, id)
	if err != nil {
		return mergePage{}, err
	}
	return mergePage{Base: base, PR: pr}, nil
}

func mergeCheck(r *lweb.Request, pr *store.PullRequest) *gitrepo.MergeCheck {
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
	method := gitrepo.MergeMethod(r.PostFormValue("method"))
	if !method.Valid() {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownMethod", nil)
	}
	message := ""
	if method == gitrepo.MethodSquash {
		message = fmt.Sprintf("%s (#%d)", pr.Title, pr.ID)
	}

	svc := services.From(r)
	if _, err := actions.MergePull(r, svc.Store, svc.Pulls, pr, method, message); err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrVersionConflict) || errors.Is(err, store.ErrInvalidPRTransition) || errors.Is(err, store.ErrMergeInProgress) || errors.Is(err, store.ErrDuplicatePR) || errors.Is(err, store.ErrSameRef) {
			return pullerror.Error(err)
		}
		var conflict *gitrepo.ConflictError
		var dirty *gitrepo.DirtyWorktreeError
		lang := i18n.StateFrom(r.Context()).Lang
		errMsg := ""
		switch {
		case errors.As(err, &conflict):
			errMsg = fmt.Sprintf(legacyweb.MessageText(lang, "ErrMergeConflict"), strings.Join(conflict.Files, ", "))
		case errors.As(err, &dirty):
			errMsg = legacyweb.MessageText(lang, "ErrDirtyWorktree")
		case errors.Is(err, gitrepo.ErrConcurrentUpdate):
			errMsg = legacyweb.MessageText(lang, "ErrBaseMoved")
		default:
			return lweb.Fail(err)
		}
		page.Check = mergeCheck(r, pr)
		page.Error = errMsg
		return lweb.View("pulls.merge", page).WithStatus(http.StatusConflict)
	}

	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}
