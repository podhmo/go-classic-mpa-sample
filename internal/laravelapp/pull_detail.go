package laravelapp

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
)

type pullDetailPage struct {
	workspacePage
	PR             *store.PullRequest
	Commits        []gitrepo.Commit
	Merge          *gitrepo.MergeCheck
	PinNeedsRepair bool
	PinRepairable  bool
	Comments       []*store.PRComment
	Comment        *store.PRComment
	CommentDraft   string
	CommentError   string
}

type pullCommentPage struct {
	workspacePage
	PR      *store.PullRequest
	Comment *store.PRComment
}

type pullCommentFragmentData struct {
	C         *store.PRComment
	PR        *store.PullRequest
	Workspace *store.Workspace
}

func (h *Pulls) requirePull(r *lweb.Request) (*store.PullRequest, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, store.ErrNotFound
	}
	return h.store.GetPullRequest(r, id)
}

func pullDiffRange(pr *store.PullRequest) (from, to string) {
	if pr.Open() {
		return pr.BaseRef, pr.HeadRef
	}
	from, to = pr.MergeBaseSHA, pr.HeadSHA
	if from == "" {
		from = pr.BaseRef
	}
	if to == "" {
		to = gitrepo.PinRef(pr.ID)
	}
	return from, to
}

func (h *Pulls) loadPullView(r *lweb.Request, pr *store.PullRequest) (commits []gitrepo.Commit, check *gitrepo.MergeCheck) {
	from, to := pullDiffRange(pr)
	open := pr.Open()
	if open {
		baseSHA, headSHA, err := h.repo.RevParsePair(r.Context(), pr.BaseRef, pr.HeadRef)
		if err != nil {
			log.Printf("laravelapp: pulls: resolve refs #%d: %v", pr.ID, err)
			return nil, nil
		}
		from, to = baseSHA, headSHA
	}
	if c, err := h.repo.Log(r.Context(), from, to); err == nil {
		commits = c
	} else {
		log.Printf("laravelapp: pulls: log %s..%s: %v", from, to, err)
	}
	if open {
		if mc, err := h.repo.CheckMergeResolved(r.Context(), from, to); err == nil {
			check = mc
		} else {
			log.Printf("laravelapp: pulls: check merge #%d: %v", pr.ID, err)
		}
	}
	return commits, check
}

func (h *Pulls) pinRepairState(r *lweb.Request, pr *store.PullRequest) (needs, repairable bool) {
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHA
	}
	needs, _, err := h.repo.PinRepairState(r.Context(), pr.ID, expected)
	if err != nil || !needs {
		return needs, false
	}
	if pr.Open() {
		_, err = h.repo.RevParse(r.Context(), pr.HeadRef)
		return true, err == nil
	}
	return true, expected != ""
}

func (h *Pulls) detailPage(r *lweb.Request) (pullDetailPage, error) {
	base, err := h.page(r)
	if err != nil {
		return pullDetailPage{}, err
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullDetailPage{}, err
	}
	comments, err := h.store.ListPRComments(r, pr.ID)
	if err != nil {
		return pullDetailPage{}, err
	}
	commits, check := h.loadPullView(r, pr)
	pinNeeds, pinRepairable := h.pinRepairState(r, pr)
	return pullDetailPage{
		workspacePage:  base,
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		Comments:       comments,
	}, nil
}

func (h *Pulls) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return pullError(err)
	}
	return lweb.View("pulls.show", page)
}

func (h *Pulls) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return pullError(err)
	}
	return lweb.View("pulls.show", page).Fragment("pr_article")
}

func parsePullCommentIDs(r *lweb.Request) (map[int64]bool, error) {
	raw, present := r.URL.Query()["ids"]
	if !present {
		return nil, nil
	}
	ids := map[int64]bool{}
	for _, part := range strings.Split(strings.Join(raw, ","), ",") {
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			return nil, fmt.Errorf("invalid comment id %q", part)
		}
		ids[id] = true
	}
	return ids, nil
}

func filterPRComments(comments []*store.PRComment, ids map[int64]bool) []*store.PRComment {
	if ids == nil {
		return comments
	}
	out := comments[:0]
	for _, comment := range comments {
		if ids[comment.ID] {
			out = append(out, comment)
		}
	}
	return out
}

func (h *Pulls) CommentsFragment(r *lweb.Request) *lweb.Response {
	pr, err := h.requirePull(r)
	if err != nil {
		return pullError(err)
	}
	ids, err := parsePullCommentIDs(r)
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	comments, err := h.store.ListPRComments(r, pr.ID)
	if err != nil {
		return pullError(err)
	}
	base, err := h.page(r)
	if err != nil {
		return pullError(err)
	}
	return lweb.View("pulls.show", pullDetailPage{
		workspacePage: base,
		PR:            pr,
		Comments:      filterPRComments(comments, ids),
	}).Fragment("pr_comments_update")
}

func (h *Pulls) DetailEvents(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullError(err)
	}
	ch, unsub := h.hub.Subscribe(events.PullRequestTopic(pr.ID))
	return lweb.EventStream{
		KeepAlive: 25 * time.Second,
		Stream: func(send func(lweb.Event) error) error {
			defer unsub()
			for {
				select {
				case <-r.Done():
					return nil
				case change := <-ch:
					if err := send(lweb.Event{Name: change.Kind, Data: change, ID: strconv.FormatInt(change.Seq, 10)}); err != nil {
						return err
					}
				}
			}
		},
	}.Response()
}

func (h *Pulls) commentPage(r *lweb.Request) (pullCommentPage, error) {
	base, err := h.page(r)
	if err != nil {
		return pullCommentPage{}, err
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullCommentPage{}, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return pullCommentPage{}, store.ErrNotFound
	}
	comments, err := h.store.ListPRComments(r, pr.ID)
	if err != nil {
		return pullCommentPage{}, err
	}
	for _, comment := range comments {
		if comment.ID == commentID {
			return pullCommentPage{workspacePage: base, PR: pr, Comment: comment}, nil
		}
	}
	return pullCommentPage{}, store.ErrNotFound
}

func pullCommentEditModel(page pullCommentPage, lang string) issueCommentEditPage {
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
	heading := fmt.Sprintf(legacyweb.MessageText(lang, "EditComment"), page.Comment.ID)
	return issueCommentEditPage{
		workspacePage: page.workspacePage,
		Heading:       heading,
		Action:        fmt.Sprintf("%s/comments/%d/edit", detailURL, page.Comment.ID),
		CancelURL:     fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
		Body:          page.Comment.Body,
		Version:       page.Comment.Version,
	}
}

func (h *Pulls) EditComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return pullError(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	return lweb.View("issues.comment_edit", pullCommentEditModel(page, lang))
}

func (h *Pulls) UpdateComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return pullError(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := issueCommentEditInput{lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	if err := h.store.UpdatePRCommentVersion(r, page.PR.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		return pullError(err)
	}
	return redirectWithDraftCleanup(pullCommentEditModel(page, lang).CancelURL, form.DraftKey)
}

func (h *Pulls) DeleteComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return pullError(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
	return lweb.View("issues.comment_delete", issueCommentDeletePage{
		workspacePage: page.workspacePage,
		Heading:       fmt.Sprintf(legacyweb.MessageText(lang, "DeleteComment"), page.Comment.ID),
		Preview:       commentExcerpt(page.Comment.Body),
		Action:        fmt.Sprintf("%s/comments/%d/delete", detailURL, page.Comment.ID),
		CancelURL:     fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
	})
}

func (h *Pulls) DestroyComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return pullError(err)
	}
	if err := h.store.DeletePRComment(r, page.PR.ID, page.Comment.ID); err != nil {
		return pullError(err)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", page.PR.ID)).WithStatus(http.StatusSeeOther)
}

func (h *Pulls) HideComment(r *lweb.Request) *lweb.Response {
	return h.setCommentHidden(r, true)
}

func (h *Pulls) UnhideComment(r *lweb.Request) *lweb.Response {
	return h.setCommentHidden(r, false)
}

func (h *Pulls) setCommentHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return pullError(err)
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
		if !store.ValidHideReason(reason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", nil)
		}
	}
	if err := h.store.SetPRCommentHidden(r, page.PR.ID, page.Comment.ID, reason); err != nil {
		if errors.Is(err, store.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return pullError(err)
	}
	anchor := fmt.Sprintf("/pulls/%d#comment-%d", page.PR.ID, page.Comment.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	comments, err := h.store.ListPRComments(r, page.PR.ID)
	if err != nil {
		return pullError(err)
	}
	for _, comment := range comments {
		if comment.ID == page.Comment.ID {
			return lweb.View("pulls.show", pullCommentFragmentData{
				C:         comment,
				PR:        page.PR,
				Workspace: page.Workspace,
			}).Fragment("pr_comment")
		}
	}
	return pullError(store.ErrNotFound)
}
