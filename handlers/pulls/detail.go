package pulls

import (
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
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
)

type pullDetailPage struct {
	layout.Base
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

func (h *Handlers) requirePull(r *lweb.Request) (*store.PullRequest, error) {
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

func (h *Handlers) loadPullView(r *lweb.Request, pr *store.PullRequest) (commits []gitrepo.Commit, check *gitrepo.MergeCheck) {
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

func (h *Handlers) pinRepairState(r *lweb.Request, pr *store.PullRequest) (needs, repairable bool) {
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

func (h *Handlers) detailPage(r *lweb.Request) (pullDetailPage, error) {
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
		Base:           base,
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		Comments:       comments,
	}, nil
}

func (h *Handlers) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.show", page)
}

func (h *Handlers) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return pullerror.Error(err)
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

func (h *Handlers) CommentsFragment(r *lweb.Request) *lweb.Response {
	pr, err := h.requirePull(r)
	if err != nil {
		return pullerror.Error(err)
	}
	ids, err := parsePullCommentIDs(r)
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	comments, err := h.store.ListPRComments(r, pr.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	base, err := h.page(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.show", pullDetailPage{
		Base:     base,
		PR:       pr,
		Comments: filterPRComments(comments, ids),
	}).Fragment("pr_comments_update")
}

func (h *Handlers) DetailEvents(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullerror.Error(err)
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
