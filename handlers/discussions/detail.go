package discussions

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/export"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type discussionDetailPage = discussionload.Detail

func discussionDetailURL(ws *models.Workspace, discussion *models.Discussion) string {
	return discussionload.URL(ws, discussion)
}

func (h *dependencies) detailPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.Load(r)
}

func findDiscussionThread(threads []models.DiscussionThread, id int64) *models.DiscussionThread {
	return discussionload.FindThread(threads, id)
}

func findDiscussionReply(thread *models.DiscussionThread, id int64) *models.DiscussionComment {
	return discussionload.FindReply(thread, id)
}

func (h *dependencies) threadPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.LoadThread(r)
}

func (h *dependencies) replyPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.LoadReply(r)
}

func (h *dependencies) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page)
}

func (h *dependencies) Markdown(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.Text(export.DiscussionMarkdown(legacyconv.Discussion(page.Discussion), legacyconv.DiscussionThreads(page.Threads), page.Workspace.Slug)).
		WithHeader("Content-Type", "text/markdown; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("discussion-%d.md", page.Discussion.ID)))
}

func (h *dependencies) DetailEvents(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	ch, unsub := h.hub.Subscribe(events.DiscussionTopic(page.Discussion.ID))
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

func parseLaravelIDSet(r *lweb.Request) (map[int64]bool, error) {
	raw, present := r.URL.Query()["ids"]
	if !present {
		return nil, nil
	}
	set := map[int64]bool{}
	for _, part := range strings.Split(strings.Join(raw, ","), ",") {
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			return nil, errors.New("bad id")
		}
		set[id] = true
	}
	return set, nil
}

func filterDiscussionThreads(threads []models.DiscussionThread, ids map[int64]bool) []models.DiscussionThread {
	if ids == nil {
		return threads
	}
	out := make([]models.DiscussionThread, 0, len(ids))
	for _, thread := range threads {
		if ids[thread.ID] {
			out = append(out, thread)
		}
	}
	return out
}

func filterDiscussionReplies(comments []models.DiscussionComment, ids map[int64]bool) []models.DiscussionComment {
	if ids == nil {
		return comments
	}
	out := make([]models.DiscussionComment, 0, len(ids))
	for _, comment := range comments {
		if ids[comment.ID] {
			out = append(out, comment)
		}
	}
	return out
}

func (h *dependencies) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page).Fragment("discussion_article")
}

func (h *dependencies) ThreadsFragment(r *lweb.Request) *lweb.Response {
	ids, err := parseLaravelIDSet(r)
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	page.Threads = filterDiscussionThreads(page.Threads, ids)
	return lweb.View("discussions.show", page).Fragment("discussion_threads_update")
}

func (h *dependencies) RepliesFragment(r *lweb.Request) *lweb.Response {
	threadID, err := strconv.ParseInt(r.URL.Query().Get("thread"), 10, 64)
	if err != nil || threadID < 1 {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidThreadID", nil)
	}
	ids, err := parseLaravelIDSet(r)
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	thread := findDiscussionThread(page.Threads, threadID)
	if thread == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	page.Comments = filterDiscussionReplies(thread.Comments, ids)
	return lweb.View("discussions.show", page).Fragment("discussion_replies_update")
}

func bindHideReason(r *lweb.Request, hide bool) (string, *lweb.Response) {
	if !hide {
		return "", nil
	}
	var form struct {
		Reason string `json:"reason"`
	}
	if err := r.BindInto(&form); err != nil {
		return "", lweb.Fail(err)
	}
	if !store.ValidHideReason(form.Reason) {
		return "", apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", nil)
	}
	return form.Reason, nil
}
