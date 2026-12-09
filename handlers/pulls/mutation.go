package pulls

import (
	"errors"
	"fmt"
	"log"
	"net/http"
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
)

type pullMergePage struct {
	layout.Base
	PR    *store.PullRequest
	Check *gitrepo.MergeCheck
	Error string
}

// UpdateStatus applies close/reopen. Close archives the currently visible
// head and merge-base after moving the protective pin, so closed PR diffs
// survive branch deletion or later force-pushes.
func (h *Handlers) UpdateStatus(r *lweb.Request) *lweb.Response {
	pr, err := h.requirePull(r)
	if err != nil {
		return pullError(err)
	}
	switch r.PostFormValue("status") {
	case "closed":
		if !pr.Open() {
			return apperror.Failure(http.StatusConflict, "ErrPRTransitionH", "ErrCloseOnlyM", nil)
		}
		svc := services.From(r)
		if err := actions.ClosePull(r, svc.Store, svc.Pulls, pr); err != nil {
			return pullError(err)
		}
	case "open":
		if err := h.store.ReopenPullRequest(r, pr.ID); err != nil {
			return pullError(err)
		}
	default:
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownStatus", nil)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}

// RepairPin is intentionally idempotent: a healthy pin redirects without a
// git write, while a missing/stale pin is repaired by compare-and-swap against
// the value observed during the health check.
func (h *Handlers) RepairPin(r *lweb.Request) *lweb.Response {
	pr, err := h.requirePull(r)
	if err != nil {
		return pullError(err)
	}
	if _, err := actions.RepairPullPin(r, services.From(r).Pulls, pr); err != nil {
		if errors.Is(err, actions.ErrPinUnrepairable) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinUnrepairable", nil)
		}
		if errors.Is(err, gitrepo.ErrConcurrentUpdate) {
			return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinConflict", err)
		}
		return pullError(err)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}

func (h *Handlers) mergePage(r *lweb.Request) (pullMergePage, error) {
	base, err := h.page(r)
	if err != nil {
		return pullMergePage{}, err
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullMergePage{}, err
	}
	return pullMergePage{Base: base, PR: pr}, nil
}

func (h *Handlers) mergeCheck(r *lweb.Request, pr *store.PullRequest) *gitrepo.MergeCheck {
	check, err := h.repo.CheckMerge(r.Context(), pr.BaseRef, pr.HeadRef)
	if err != nil {
		log.Printf("laravelapp: pulls: check merge #%d: %v", pr.ID, err)
		return nil
	}
	return check
}

// MergeForm serves the confirmation page with the live conflict preview.
func (h *Handlers) MergeForm(r *lweb.Request) *lweb.Response {
	page, err := h.mergePage(r)
	if err != nil {
		return pullError(err)
	}
	if !page.PR.Open() {
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeOnlyM", nil)
	}
	page.Check = h.mergeCheck(r, page.PR)
	return lweb.View("pulls.merge", page)
}

// Merge performs the git merge while holding the DB reservation, then records
// the produced SHAs. Conflict, dirty-worktree, and concurrent-update failures
// re-render the confirmation page so the user can retry after the refs change.
func (h *Handlers) Merge(r *lweb.Request) *lweb.Response {
	page, err := h.mergePage(r)
	if err != nil {
		return pullError(err)
	}
	pr := page.PR
	if !pr.Open() {
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeOnlyM", nil)
	}
	method := gitrepo.MergeMethod(r.PostFormValue("method"))
	if !method.Valid() {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrUnknownMethod", nil)
	}
	msg := ""
	if method == gitrepo.MethodSquash {
		msg = fmt.Sprintf("%s (#%d)", pr.Title, pr.ID)
	}
	svc := services.From(r)
	if _, err := actions.MergePull(r, svc.Store, svc.Pulls, pr, method, msg); err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrVersionConflict) || errors.Is(err, store.ErrInvalidPRTransition) || errors.Is(err, store.ErrMergeInProgress) || errors.Is(err, store.ErrDuplicatePR) || errors.Is(err, store.ErrSameRef) {
			return pullError(err)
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
		page.Check = h.mergeCheck(r, pr)
		page.Error = errMsg
		return lweb.View("pulls.merge", page).WithStatus(http.StatusConflict)
	}

	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}
