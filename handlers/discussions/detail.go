package discussions

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/export"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type discussionDetailPage = discussionload.Detail

func detailPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.Load(r)
}

func findDiscussionThread(threads []models.DiscussionThread, id int64) *models.DiscussionThread {
	return discussionload.FindThread(threads, id)
}

func findDiscussionReply(thread *models.DiscussionThread, id int64) *models.DiscussionComment {
	return discussionload.FindReply(thread, id)
}

func threadPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.LoadThread(r)
}

func replyPage(r *lweb.Request) (discussionDetailPage, error) {
	return discussionload.LoadReply(r)
}

func Show(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page)
}

func Markdown(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.Text(export.DiscussionMarkdown(page.Discussion, page.Threads, page.Workspace.Slug)).
		WithHeader("Content-Type", "text/markdown; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("discussion-%d.md", page.Discussion.ID)))
}

func DetailEvents(r *lweb.Request) *lweb.Response {
	hub := services.From(r).Hub
	if hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	ch, unsub := hub.Subscribe(liveupdates.DiscussionTopic(page.Discussion.ID))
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

func ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page).Fragment("discussion_article")
}

func ThreadsFragment(r *lweb.Request) *lweb.Response {
	ids, err := partial.IDSet(r, "ids")
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	page.Threads = filterDiscussionThreads(page.Threads, ids)
	return lweb.View("discussions.show", page).Fragment("discussion_threads_update")
}

type repliesFragmentQuery struct {
	ThreadID int64 `json:"thread"`
}

func (q *repliesFragmentQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.ThreadID, rule.Required, rule.Min(1)))
}

func RepliesFragment(r *lweb.Request) *lweb.Response {
	var query repliesFragmentQuery
	if err := r.QueryInto(&query); err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidThreadID", nil)
	}
	threadID := query.ThreadID
	ids, err := partial.IDSet(r, "ids")
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	page, err := detailPage(r)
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
