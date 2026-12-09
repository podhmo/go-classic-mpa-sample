// Package discussionthreads owns edit and delete for posts nested under a discussion.
package discussionthreads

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

func editModel(page discussionload.Detail, lang string) comments.EditPage {
	detailURL := discussionload.URL(page.Workspace, page.Discussion)
	return comments.EditPage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(uimessages.MessageText(lang, "EditThread"), page.Thread.ID),
		Action:    fmt.Sprintf("%s/threads/%d/edit", detailURL, page.Thread.ID),
		CancelURL: fmt.Sprintf("%s#thread-%d", detailURL, page.Thread.ID),
		Body:      page.Thread.Body,
		Version:   page.Thread.Version,
	}
}

func Edit(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadThread(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.comment_edit", editModel(page, i18n.StateFrom(r.Context()).Lang))
}

func Update(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadThread(r)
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
	if err := actions.UpdateDiscussionThread(r, page.Discussion.ID, page.Thread.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, actions.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	return draft.RedirectWithCleanup(editModel(page, lang).CancelURL, form.DraftKey)
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadThread(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := discussionload.URL(page.Workspace, page.Discussion)
	return lweb.View("discussions.post_delete", deletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(uimessages.MessageText(lang, "DeleteThread"), page.Thread.ID),
		Noun:      "thread",
		Preview:   comments.Excerpt(page.Thread.Body),
		Replies:   len(page.Thread.Comments),
		Action:    fmt.Sprintf("%s/threads/%d/delete", detailURL, page.Thread.ID),
		CancelURL: fmt.Sprintf("%s#thread-%d", detailURL, page.Thread.ID),
	})
}

func Destroy(r *lweb.Request) *lweb.Response {
	page, err := discussionload.LoadThread(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteDiscussionThread(r, page.Discussion.ID, page.Thread.ID); err != nil {
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "discussions.show", "workspace", page.Workspace.Slug, "id", page.Discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}
