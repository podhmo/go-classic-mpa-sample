package discussions

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/export"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type discussionDetailPage struct {
	layout.Base
	Discussion *store.Discussion
	Threads    []*store.DiscussionThread
	Thread     *store.DiscussionThread
	Comment    *store.DiscussionComment
	Comments   []*store.DiscussionComment
}

type discussionPostInput struct {
	Body     string `json:"body"`
	ThreadID string `json:"thread_id"`

	lang string
}

func (f *discussionPostInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(legacyweb.MessageText(f.lang, "BodyRequired")),
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
}

type discussionPostEditInput struct {
	Body     string `json:"body"`
	Version  int64  `json:"version"`
	DraftKey string `json:"draft_key"`

	lang string
}

func (f *discussionPostEditInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(legacyweb.MessageText(f.lang, "BodyRequired")),
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
}

type discussionPostDeletePage struct {
	layout.Base
	Heading   string
	Noun      string
	Preview   string
	Replies   int
	Action    string
	CancelURL string
}

func discussionDetailURL(ws *store.Workspace, discussion *store.Discussion) string {
	return fmt.Sprintf("/w/%s/discussions/%d", ws.Slug, discussion.ID)
}

func (h *Handlers) detailPage(r *lweb.Request) (discussionDetailPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionDetailPage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return discussionDetailPage{}, store.ErrNotFound
	}
	discussion, err := h.store.GetDiscussion(r, id)
	if err != nil {
		return discussionDetailPage{}, err
	}
	if discussion.WorkspaceID != base.Workspace.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return discussionDetailPage{}, store.ErrNotFound
		}
		real, err := h.store.WorkspaceByID(r, discussion.WorkspaceID)
		if err != nil {
			return discussionDetailPage{}, err
		}
		return discussionDetailPage{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	threads, err := h.store.ListDiscussionThreads(r, discussion.ID)
	if err != nil {
		return discussionDetailPage{}, err
	}
	return discussionDetailPage{Base: base, Discussion: discussion, Threads: threads}, nil
}

func findDiscussionThread(threads []*store.DiscussionThread, id int64) *store.DiscussionThread {
	for _, thread := range threads {
		if thread.ID == id {
			return thread
		}
	}
	return nil
}

func findDiscussionReply(thread *store.DiscussionThread, id int64) *store.DiscussionComment {
	if thread == nil {
		return nil
	}
	for _, comment := range thread.Comments {
		if comment.ID == id {
			return comment
		}
	}
	return nil
}

func (h *Handlers) threadPage(r *lweb.Request) (discussionDetailPage, error) {
	page, err := h.detailPage(r)
	if err != nil {
		return page, err
	}
	threadID, err := strconv.ParseInt(r.PathValue("tid"), 10, 64)
	if err != nil || threadID <= 0 {
		return page, store.ErrNotFound
	}
	page.Thread = findDiscussionThread(page.Threads, threadID)
	if page.Thread == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

func (h *Handlers) replyPage(r *lweb.Request) (discussionDetailPage, error) {
	page, err := h.threadPage(r)
	if err != nil {
		return page, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return page, store.ErrNotFound
	}
	page.Comment = findDiscussionReply(page.Thread, commentID)
	if page.Comment == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

func (h *Handlers) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page)
}

func (h *Handlers) Markdown(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.Text(export.DiscussionMarkdown(page.Discussion, page.Threads, page.Workspace.Slug)).
		WithHeader("Content-Type", "text/markdown; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("discussion-%d.md", page.Discussion.ID)))
}

func (h *Handlers) DetailEvents(r *lweb.Request) *lweb.Response {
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

func filterDiscussionThreads(threads []*store.DiscussionThread, ids map[int64]bool) []*store.DiscussionThread {
	if ids == nil {
		return threads
	}
	out := make([]*store.DiscussionThread, 0, len(ids))
	for _, thread := range threads {
		if ids[thread.ID] {
			out = append(out, thread)
		}
	}
	return out
}

func filterDiscussionReplies(comments []*store.DiscussionComment, ids map[int64]bool) []*store.DiscussionComment {
	if ids == nil {
		return comments
	}
	out := make([]*store.DiscussionComment, 0, len(ids))
	for _, comment := range comments {
		if ids[comment.ID] {
			out = append(out, comment)
		}
	}
	return out
}

func (h *Handlers) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", page).Fragment("discussion_article")
}

func (h *Handlers) ThreadsFragment(r *lweb.Request) *lweb.Response {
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

func (h *Handlers) RepliesFragment(r *lweb.Request) *lweb.Response {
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

func parseReplyThreadID(raw string) (int64, bool) {
	if raw == "" {
		return 0, true
	}
	threadID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || threadID <= 0 {
		return 0, false
	}
	return threadID, true
}

func (h *Handlers) invalidPost(r *lweb.Request, invalid *lweb.InputError, form discussionPostInput, threadID int64) *lweb.Response {
	return partial.InvalidForm(r, invalid, map[string]any{"body": form.Body, "thread_id": form.ThreadID}, func() *lweb.Response {
		page, err := h.detailPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		if threadID != 0 {
			thread := findDiscussionThread(page.Threads, threadID)
			if thread == nil {
				return lweb.Abort(http.StatusNotFound)
			}
			return lweb.View("discussions.show", viewdata.Dict(
				"Discussion", page.Discussion,
				"Workspace", page.Workspace,
				"C", thread,
			)).Fragment("discussion_reply_form")
		}
		return lweb.View("discussions.show", page).Fragment("discussion_comment_form")
	})
}

func (h *Handlers) StorePost(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := discussionPostInput{lang: lang}
	validationErr := r.ValidateInto(&form)
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	threadID, validThreadID := parseReplyThreadID(strings.TrimSpace(form.ThreadID))
	errorThreadID := threadID
	if errorThreadID == 0 || findDiscussionThread(page.Threads, errorThreadID) == nil {
		errorThreadID = 0
	}
	retargetError := func(invalid *lweb.InputError) *lweb.InputError {
		if invalid == nil {
			return nil
		}
		if errorThreadID == 0 {
			invalid.Bag = "thread"
		} else {
			invalid.Bag = fmt.Sprintf("reply-%d", errorThreadID)
		}
		return invalid
	}
	redirectInvalid := func(invalid *lweb.InputError) *lweb.Response {
		target := detailURL + "#comments"
		if errorThreadID != 0 {
			target = fmt.Sprintf("%s#thread-%d", detailURL, errorThreadID)
		}
		return lweb.Redirect(target).WithErrors(invalid).WithInput()
	}
	if !validThreadID {
		invalid := retargetError(partial.InputError("body", legacyweb.MessageText(lang, "ErrReplyTarget")))
		if res := h.invalidPost(r, invalid, form, errorThreadID); res != nil {
			return res
		}
		return redirectInvalid(invalid)
	}
	if validationErr != nil {
		invalid := retargetError(partial.ValidationInputError(validationErr))
		if res := h.invalidPost(r, invalid, form, errorThreadID); res != nil {
			return res
		}
		if invalid == nil {
			return lweb.Fail(validationErr)
		}
		return redirectInvalid(invalid)
	}

	var authorID int64
	if page.User != nil {
		authorID = page.User.ID
	}
	var postID int64
	if threadID == 0 {
		postID, err = h.store.CreateDiscussionThread(r, page.Discussion.ID, form.Body, authorID)
	} else {
		postID, err = h.store.CreateDiscussionComment(r, page.Discussion.ID, threadID, form.Body, authorID)
	}
	if errors.Is(err, store.ErrInvalidThread) {
		invalid := retargetError(partial.InputError("body", legacyweb.MessageText(lang, "ErrThreadOnly")))
		if res := h.invalidPost(r, invalid, form, errorThreadID); res != nil {
			return res
		}
		return redirectInvalid(invalid)
	}
	if err != nil {
		return workspace.Error(err)
	}

	if !partial.Wants(r) {
		anchor := "thread"
		if threadID != 0 {
			anchor = "comment"
		}
		return lweb.Redirect(fmt.Sprintf("%s#%s-%d", detailURL, anchor, postID)).WithStatus(http.StatusSeeOther)
	}

	discussion, err := h.store.GetDiscussion(r, page.Discussion.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Discussion = discussion
	now := date.Now(r).UTC()
	if threadID == 0 {
		page.Thread = &store.DiscussionThread{
			ID:           postID,
			DiscussionID: page.Discussion.ID,
			Body:         form.Body,
			Author:       page.User,
			CreatedAt:    now,
		}
		return lweb.View("discussions.show", page).Fragment("discussion_comment_append")
	}
	page.Comment = &store.DiscussionComment{
		ID:        postID,
		ThreadID:  threadID,
		Body:      form.Body,
		Author:    page.User,
		CreatedAt: now,
	}
	return lweb.View("discussions.show", page).Fragment("discussion_reply_append")
}

func (h *Handlers) UpdateAnswer(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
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
	if err := h.store.SetThreadAnswer(r, page.Discussion.ID, threadID, answer); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return lweb.Abort(http.StatusNotFound)
		}
		if errors.Is(err, store.ErrNotAnswerable) {
			return apperror.Failure(http.StatusUnprocessableEntity, "ErrAnswerQAH", "ErrAnswerQAM", err)
		}
		return workspace.Error(err)
	}
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	if !partial.Wants(r) {
		return lweb.Redirect(fmt.Sprintf("%s#thread-%d", detailURL, threadID)).WithStatus(http.StatusSeeOther)
	}

	page, err = h.detailPage(r)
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

func discussionThreadEditModel(page discussionDetailPage, lang string) comments.EditPage {
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	return comments.EditPage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(legacyweb.MessageText(lang, "EditThread"), page.Thread.ID),
		Action:    fmt.Sprintf("%s/threads/%d/edit", detailURL, page.Thread.ID),
		CancelURL: fmt.Sprintf("%s#thread-%d", detailURL, page.Thread.ID),
		Body:      page.Thread.Body,
		Version:   page.Thread.Version,
	}
}

func discussionReplyEditModel(page discussionDetailPage, lang string) comments.EditPage {
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	return comments.EditPage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(legacyweb.MessageText(lang, "EditComment"), page.Comment.ID),
		Action:    fmt.Sprintf("%s/threads/%d/comments/%d/edit", detailURL, page.Thread.ID, page.Comment.ID),
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
		Body:      page.Comment.Body,
		Version:   page.Comment.Version,
	}
}

func (h *Handlers) EditThread(r *lweb.Request) *lweb.Response {
	page, err := h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.comment_edit", discussionThreadEditModel(page, i18n.StateFrom(r.Context()).Lang))
}

func (h *Handlers) UpdateThread(r *lweb.Request) *lweb.Response {
	page, err := h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := discussionPostEditInput{lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	if err := h.store.UpdateDiscussionThreadVersion(r, page.Discussion.ID, page.Thread.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, store.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	return draft.RedirectWithCleanup(discussionThreadEditModel(page, lang).CancelURL, form.DraftKey)
}

func (h *Handlers) EditReply(r *lweb.Request) *lweb.Response {
	page, err := h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.comment_edit", discussionReplyEditModel(page, i18n.StateFrom(r.Context()).Lang))
}

func (h *Handlers) UpdateReply(r *lweb.Request) *lweb.Response {
	page, err := h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := discussionPostEditInput{lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	if err := h.store.UpdateDiscussionCommentVersion(r, page.Discussion.ID, page.Thread.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, store.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	return draft.RedirectWithCleanup(discussionReplyEditModel(page, lang).CancelURL, form.DraftKey)
}

func (h *Handlers) DeleteThread(r *lweb.Request) *lweb.Response {
	page, err := h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	return lweb.View("discussions.post_delete", discussionPostDeletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(legacyweb.MessageText(lang, "DeleteThread"), page.Thread.ID),
		Noun:      "thread",
		Preview:   comments.Excerpt(page.Thread.Body),
		Replies:   len(page.Thread.Comments),
		Action:    fmt.Sprintf("%s/threads/%d/delete", detailURL, page.Thread.ID),
		CancelURL: fmt.Sprintf("%s#thread-%d", detailURL, page.Thread.ID),
	})
}

func (h *Handlers) DestroyThread(r *lweb.Request) *lweb.Response {
	page, err := h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := h.store.DeleteDiscussionThread(r, page.Discussion.ID, page.Thread.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(discussionDetailURL(page.Workspace, page.Discussion)).WithStatus(http.StatusSeeOther)
}

func (h *Handlers) DeleteReply(r *lweb.Request) *lweb.Response {
	page, err := h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := discussionDetailURL(page.Workspace, page.Discussion)
	return lweb.View("discussions.post_delete", discussionPostDeletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(legacyweb.MessageText(lang, "DeleteComment"), page.Comment.ID),
		Noun:      "comment",
		Preview:   comments.Excerpt(page.Comment.Body),
		Action:    fmt.Sprintf("%s/threads/%d/comments/%d/delete", detailURL, page.Thread.ID, page.Comment.ID),
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
	})
}

func (h *Handlers) DestroyReply(r *lweb.Request) *lweb.Response {
	page, err := h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := h.store.DeleteDiscussionComment(r, page.Discussion.ID, page.Thread.ID, page.Comment.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("%s#thread-%d", discussionDetailURL(page.Workspace, page.Discussion), page.Thread.ID)).WithStatus(http.StatusSeeOther)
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

func (h *Handlers) HideThread(r *lweb.Request) *lweb.Response {
	return h.setThreadHidden(r, true)
}

func (h *Handlers) UnhideThread(r *lweb.Request) *lweb.Response {
	return h.setThreadHidden(r, false)
}

func (h *Handlers) setThreadHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	reason, failure := bindHideReason(r, hide)
	if failure != nil {
		return failure
	}
	if err := h.store.SetDiscussionThreadHidden(r, page.Discussion.ID, page.Thread.ID, reason); err != nil {
		if errors.Is(err, store.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return workspace.Error(err)
	}
	anchor := fmt.Sprintf("%s#thread-%d", discussionDetailURL(page.Workspace, page.Discussion), page.Thread.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	page, err = h.threadPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", viewdata.Dict(
		"Discussion", page.Discussion,
		"Workspace", page.Workspace,
		"C", page.Thread,
	)).Fragment("discussion_comment")
}

func (h *Handlers) HideReply(r *lweb.Request) *lweb.Response {
	return h.setReplyHidden(r, true)
}

func (h *Handlers) UnhideReply(r *lweb.Request) *lweb.Response {
	return h.setReplyHidden(r, false)
}

func (h *Handlers) setReplyHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	reason, failure := bindHideReason(r, hide)
	if failure != nil {
		return failure
	}
	if err := h.store.SetDiscussionCommentHidden(r, page.Discussion.ID, page.Thread.ID, page.Comment.ID, reason); err != nil {
		if errors.Is(err, store.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return workspace.Error(err)
	}
	anchor := fmt.Sprintf("%s#comment-%d", discussionDetailURL(page.Workspace, page.Discussion), page.Comment.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	page, err = h.replyPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.show", viewdata.Dict(
		"Discussion", page.Discussion,
		"Workspace", page.Workspace,
		"C", page.Comment,
	)).Fragment("discussion_reply")
}
