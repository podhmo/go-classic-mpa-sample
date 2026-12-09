// Package discussionposts owns creating posts and replies under a discussion.
package discussionposts

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type input struct {
	Body     string `json:"body"`
	ThreadID string `json:"thread_id"`

	lang string
}

func (f *input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(legacyweb.MessageText(f.lang, "BodyRequired")),
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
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

func invalidPost(r *lweb.Request, invalid *lweb.InputError, form input, threadID int64) *lweb.Response {
	return partial.InvalidForm(r, invalid, map[string]any{"body": form.Body, "thread_id": form.ThreadID}, func() *lweb.Response {
		page, err := discussionload.Load(r)
		if err != nil {
			return lweb.Fail(err)
		}
		if threadID != 0 {
			thread := discussionload.FindThread(page.Threads, threadID)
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

func Store(r *lweb.Request) *lweb.Response {
	page, err := discussionload.Load(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := input{lang: lang}
	validationErr := r.ValidateInto(&form)
	detailURL := discussionload.URL(page.Workspace, page.Discussion)
	threadID, validThreadID := parseReplyThreadID(strings.TrimSpace(form.ThreadID))
	errorThreadID := threadID
	if errorThreadID == 0 || discussionload.FindThread(page.Threads, errorThreadID) == nil {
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
		if res := invalidPost(r, invalid, form, errorThreadID); res != nil {
			return res
		}
		return redirectInvalid(invalid)
	}
	if validationErr != nil {
		invalid := retargetError(partial.ValidationInputError(validationErr))
		if res := invalidPost(r, invalid, form, errorThreadID); res != nil {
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
	var createdAt time.Time
	if threadID == 0 {
		var thread *models.DiscussionThread
		thread, err = actions.CreateDiscussionThread(r, page.Discussion.ID, form.Body, authorID)
		if err == nil {
			postID = thread.ID
			createdAt = thread.CreatedAt
		}
	} else {
		var reply *models.DiscussionComment
		reply, err = actions.CreateDiscussionReply(r, page.Discussion.ID, threadID, form.Body, authorID)
		if err == nil {
			postID = reply.ID
			createdAt = reply.CreatedAt
		}
	}
	if errors.Is(err, actions.ErrInvalidThread) {
		invalid := retargetError(partial.InputError("body", legacyweb.MessageText(lang, "ErrThreadOnly")))
		if res := invalidPost(r, invalid, form, errorThreadID); res != nil {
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

	discussion, err := discussionload.DiscussionInWorkspace(r, page.Workspace.ID, page.Discussion.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Discussion = discussion
	if threadID == 0 {
		page.Thread = &store.DiscussionThread{
			ID:           postID,
			DiscussionID: page.Discussion.ID,
			Body:         form.Body,
			Author:       compatibility.LegacyUser(page.User),
			CreatedAt:    createdAt,
		}
		return lweb.View("discussions.show", page).Fragment("discussion_comment_append")
	}
	page.Comment = &store.DiscussionComment{
		ID:        postID,
		ThreadID:  threadID,
		Body:      form.Body,
		Author:    compatibility.LegacyUser(page.User),
		CreatedAt: createdAt,
	}
	return lweb.View("discussions.show", page).Fragment("discussion_reply_append")
}
