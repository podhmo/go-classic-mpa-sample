// Package discussionreplies owns edit and delete for replies nested under discussion posts.
package discussionreplies

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type editInput struct {
	Body     string `json:"body"`
	Version  int64  `json:"version"`
	DraftKey string `json:"draft_key"`

	lang string
}

func (f *editInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(uimessages.MessageText(f.lang, "BodyRequired")),
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
}

type deletePage struct {
	layout.Base
	Heading   string
	Noun      string
	Preview   string
	Replies   int
	Action    string
	CancelURL string
}

func editModel(r *lweb.Request, page discussionload.Detail, lang string) (comments.EditPage, error) {
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return comments.EditPage{}, err
	}
	action, err := routepath.Path(r, "discussions.replies.update", "workspace", page.Workspace.Slug, "id", page.Discussion.ID, "tid", page.Thread.ID, "cid", page.Comment.ID)
	if err != nil {
		return comments.EditPage{}, err
	}
	return comments.EditPage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(uimessages.MessageText(lang, "EditComment"), page.Comment.ID),
		Action:    action,
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
		Body:      page.Comment.Body,
		Version:   page.Comment.Version,
	}, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadReply(r)
	if err != nil {
		return workspace.Error(err)
	}
	model, err := editModel(r, page, i18n.StateFrom(r.Context()).Lang)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.comment_edit", model)
}

func Update(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadReply(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := editInput{lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	if err := actions.UpdateDiscussionReply(r, page.Discussion.ID, page.Thread.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, actions.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	model, err := editModel(r, page, lang)
	if err != nil {
		return lweb.Fail(err)
	}
	return draft.RedirectWithCleanup(model.CancelURL, form.DraftKey)
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadReply(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	action, err := routepath.Path(r, "discussions.replies.destroy", "workspace", page.Workspace.Slug, "id", page.Discussion.ID, "tid", page.Thread.ID, "cid", page.Comment.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("discussions.post_delete", deletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(uimessages.MessageText(lang, "DeleteComment"), page.Comment.ID),
		Noun:      "comment",
		Preview:   comments.Excerpt(page.Comment.Body),
		Action:    action,
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
	})
}

func Destroy(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadReply(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteDiscussionReply(r, page.Discussion.ID, page.Thread.ID, page.Comment.ID); err != nil {
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithFragment(fmt.Sprintf("thread-%d", page.Thread.ID)).WithStatus(http.StatusSeeOther)
}
