// Package pullcomments owns comments nested under a pull request.
package pullcomments

import (
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

func editModel(page pullload.CommentDetail, lang string) comments.EditPage {
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
	heading := fmt.Sprintf(legacyweb.MessageText(lang, "EditComment"), page.Comment.ID)
	return comments.EditPage{
		Base:      page.Base,
		Heading:   heading,
		Action:    fmt.Sprintf("%s/comments/%d/edit", detailURL, page.Comment.ID),
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
		Body:      page.Comment.Body,
		Version:   page.Comment.Version,
	}
}

func Edit(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := pullload.LoadComment(r, st)
	if err != nil {
		return pullerror.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	return lweb.View("issues.comment_edit", editModel(page, lang))
}

func Update(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := pullload.LoadComment(r, st)
	if err != nil {
		return pullerror.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	form := comments.NewEditInput(lang)
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	if err := st.UpdatePRCommentVersion(r, page.PR.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		return pullerror.Error(err)
	}
	return draft.RedirectWithCleanup(editModel(page, lang).CancelURL, form.DraftKey)
}

func Delete(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := pullload.LoadComment(r, st)
	if err != nil {
		return pullerror.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
	return lweb.View("issues.comment_delete", comments.DeletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(legacyweb.MessageText(lang, "DeleteComment"), page.Comment.ID),
		Preview:   comments.Excerpt(page.Comment.Body),
		Action:    fmt.Sprintf("%s/comments/%d/delete", detailURL, page.Comment.ID),
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
	})
}

func Destroy(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := pullload.LoadComment(r, st)
	if err != nil {
		return pullerror.Error(err)
	}
	if err := st.DeletePRComment(r, page.PR.ID, page.Comment.ID); err != nil {
		return pullerror.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/pulls/%d", page.PR.ID)).WithStatus(http.StatusSeeOther)
}
