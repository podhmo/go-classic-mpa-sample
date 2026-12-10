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
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type replyThreadID int64

func (id *replyThreadID) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		*id = 0
		return nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed <= 0 {
		*id = -1
		return nil
	}
	*id = replyThreadID(parsed)
	return nil
}

func (id replyThreadID) invalid() bool {
	return id < 0
}

func (id replyThreadID) value() int64 {
	if id > 0 {
		return int64(id)
	}
	return 0
}

type input struct {
	Body     string        `json:"body"`
	ThreadID replyThreadID `json:"thread_id"`

	lang string
}

func (f *input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(uimessages.MessageText(f.lang, "BodyRequired")),
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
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
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	threadID, validThreadID := form.ThreadID.value(), !form.ThreadID.invalid()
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
		fragment := "comments"
		if errorThreadID != 0 {
			fragment = fmt.Sprintf("thread-%d", errorThreadID)
		}
		return lweb.Redirect(detailURL).WithFragment(fragment).WithErrors(invalid).WithInput()
	}
	if !validThreadID {
		invalid := retargetError(partial.InputError("body", uimessages.MessageText(lang, "ErrReplyTarget")))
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
		invalid := retargetError(partial.InputError("body", uimessages.MessageText(lang, "ErrThreadOnly")))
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
		return lweb.Redirect(detailURL).WithFragment(fmt.Sprintf("%s-%d", anchor, postID)).WithStatus(http.StatusSeeOther)
	}

	discussion, err := discussionload.DiscussionInWorkspace(r, page.Workspace.ID, page.Discussion.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Discussion = discussion
	if threadID == 0 {
		page.Thread = &models.DiscussionThread{
			ID:           postID,
			DiscussionID: page.Discussion.ID,
			Body:         form.Body,
			Author:       page.User,
			CreatedAt:    createdAt,
		}
		return lweb.View("discussions.show", page).Fragment("discussion_comment_append")
	}
	page.Comment = &models.DiscussionComment{
		ID:        postID,
		ThreadID:  threadID,
		Body:      form.Body,
		Author:    page.User,
		CreatedAt: createdAt,
	}
	return lweb.View("discussions.show", page).Fragment("discussion_reply_append")
}
