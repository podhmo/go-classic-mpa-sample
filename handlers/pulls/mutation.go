package pulls

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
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

func (h *Handlers) pinRepairTarget(r *lweb.Request, pr *store.PullRequest) (string, error) {
	if pr.Open() {
		return h.repo.RevParse(r.Context(), pr.HeadRef)
	}
	return pr.HeadSHA, nil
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
		headSHA, err := h.repo.RevParse(r.Context(), pr.HeadRef)
		if err != nil {
			headSHA = ""
		}
		if headSHA != "" {
			if err := h.repo.UpdatePin(r.Context(), pr.ID, headSHA); err != nil {
				return pullError(err)
			}
		}
		mergeBase, _ := h.repo.MergeBase(r.Context(), pr.BaseRef, pr.HeadRef)
		if err := h.store.ClosePullRequest(r, pr.ID, headSHA, mergeBase); err != nil {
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
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHA
	}
	needs, current, err := h.repo.PinRepairState(r.Context(), pr.ID, expected)
	if err != nil {
		return pullError(err)
	}
	if !needs {
		return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
	}
	target, err := h.pinRepairTarget(r, pr)
	if err != nil || target == "" {
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrPinUnrepairable", nil)
	}
	if err := h.repo.RepairPin(r.Context(), pr.ID, target, current); err != nil {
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
	token, err := h.store.ReserveMerge(r, pr.ID)
	if err != nil {
		return pullError(err)
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.store.ReleaseMerge(releaseCtx, pr.ID, token); err != nil {
			log.Printf("laravelapp: pulls: release merge reservation #%d: %v", pr.ID, err)
		}
	}()

	mergeCtx, stopMerge := context.WithTimeout(r.Context(), store.MergeGitTimeout)
	res, err := h.repo.Merge(mergeCtx, pr.BaseRef, pr.HeadRef, method, msg)
	stopMerge()
	if err != nil {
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

	if err := h.repo.UpdatePin(r.Context(), pr.ID, res.HeadSHA); err != nil {
		log.Printf("laravelapp: pulls: pin #%d on merge: %v", pr.ID, err)
	}
	if err := h.store.MarkMergedWithReservation(r, pr.ID, store.PRMergeInfo{
		MergeSHA:     res.MergeSHA,
		MergeMethod:  string(res.Method),
		HeadSHA:      res.HeadSHA,
		MergeBaseSHA: res.MergeBaseSHA,
	}, token); err != nil {
		return pullError(err)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", pr.ID)).WithStatus(http.StatusSeeOther)
}
