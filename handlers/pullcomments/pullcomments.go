// Package pullcomments owns comments nested under a pull request.
package pullcomments

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

func editModel(r *lweb.Request, page pullload.CommentDetail, lang string) (comments.EditPage, error) {
	detailURL, err := routepath.Path(r, "pulls.show", "id", page.PR.ID)
	if err != nil {
		return comments.EditPage{}, err
	}
	action, err := routepath.Path(r, "pulls.comments.update", "id", page.PR.ID, "cid", page.Comment.ID)
	if err != nil {
		return comments.EditPage{}, err
	}
	heading := fmt.Sprintf(uimessages.MessageText(lang, "EditComment"), page.Comment.ID)
	return comments.EditPage{
		Base:      page.Base,
		Heading:   heading,
		Action:    action,
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
		Body:      page.Comment.Body,
		Version:   page.Comment.Version,
	}, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	page, err := pullload.LoadComment(r)
	if err != nil {
		return pullerror.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	model, err := editModel(r, page, lang)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.comment_edit", model)
}

func Update(r *lweb.Request) *lweb.Response {
	page, err := pullload.LoadComment(r)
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
	if err := actions.UpdatePRComment(r, page.PR.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		return pullerror.Error(err)
	}
	model, err := editModel(r, page, lang)
	if err != nil {
		return lweb.Fail(err)
	}
	return draft.RedirectWithCleanup(model.CancelURL, form.DraftKey)
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := pullload.LoadComment(r)
	if err != nil {
		return pullerror.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL, err := routepath.Path(r, "pulls.show", "id", page.PR.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	action, err := routepath.Path(r, "pulls.comments.destroy", "id", page.PR.ID, "cid", page.Comment.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.comment_delete", comments.DeletePage{
		Base:      page.Base,
		Heading:   fmt.Sprintf(uimessages.MessageText(lang, "DeleteComment"), page.Comment.ID),
		Preview:   comments.Excerpt(page.Comment.Body),
		Action:    action,
		CancelURL: fmt.Sprintf("%s#comment-%d", detailURL, page.Comment.ID),
	})
}

func Destroy(r *lweb.Request) *lweb.Response {
	page, err := pullload.LoadComment(r)
	if err != nil {
		return pullerror.Error(err)
	}
	if err := actions.DeletePRComment(r, page.PR.ID, page.Comment.ID); err != nil {
		return pullerror.Error(err)
	}
	detailURL, err := routepath.Path(r, "pulls.show", "id", page.PR.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}

type createInput struct {
	Body string `json:"body"`
	Path string `json:"path"`
	Line string `json:"line"`
	Side string `json:"side"`
	Back string `json:"back"`

	lang string
}

func (f *createInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(uimessages.MessageText(f.lang, "BodyRequired")),
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
}

type detailPage struct {
	pullload.Detail
	Comments     []*models.PullComment
	Comment      *models.PullComment
	CommentDraft string
}

func detail(r *lweb.Request) (detailPage, error) {
	loaded, err := pullload.Load(r)
	if err != nil {
		return detailPage{}, err
	}
	comments, err := pullload.ListComments(r, loaded.PR.ID)
	if err != nil {
		return detailPage{}, err
	}
	return detailPage{Detail: loaded, Comments: comments}, nil
}

func Store(r *lweb.Request) *lweb.Response {
	svc := services.From(r)
	page, err := detail(r)
	if err != nil {
		return pullerror.Error(err)
	}
	form := createInput{lang: i18n.StateFrom(r.Context()).Lang}
	detailURL, err := routepath.Path(r, "pulls.show", "id", page.PR.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.InvalidForm(r, partial.ValidationInputError(err), map[string]any{"body": form.Body}, func() *lweb.Response {
			page.CommentDraft = form.Body
			return lweb.View("pulls.show", page).Fragment("pr_comment_form")
		}); res != nil {
			return res
		}
		invalid := partial.ValidationInputError(err)
		if invalid == nil {
			return lweb.Fail(err)
		}
		return lweb.Redirect(detailURL).WithFragment("comments").WithErrors(invalid).WithInput()
	}

	in, anchorErr := actions.BuildPRComment(r.Context(), svc.Pulls, page.PR, form.Body, form.Path, form.Line, form.Side)
	if errors.Is(anchorErr, actions.ErrInvalidAnchor) {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", nil)
	}
	if errors.Is(anchorErr, actions.ErrAnchorPath) {
		return apperror.Failure(http.StatusUnprocessableEntity, "ErrUnprocessableH", "ErrAnchorPath", nil)
	}
	if anchorErr != nil {
		return lweb.Fail(anchorErr)
	}

	var authorID int64
	if page.User != nil {
		authorID = page.User.ID
	}
	comment, err := actions.CreatePRComment(r, page.PR.ID, in, authorID)
	if err != nil {
		if errors.Is(err, actions.ErrInvalidAnchor) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", err)
		}
		return pullerror.Error(err)
	}
	commentID := comment.ID
	if !partial.Wants(r) {
		if in.Path != "" || form.Back == "files" {
			filesURL, err := routepath.Path(r, "pulls.files", "id", page.PR.ID)
			if err != nil {
				return lweb.Fail(err)
			}
			return lweb.Redirect(filesURL).WithFragment(fmt.Sprintf("comment-%d", commentID)).WithStatus(http.StatusSeeOther)
		}
		return lweb.Redirect(detailURL).WithFragment(fmt.Sprintf("comment-%d", commentID)).WithStatus(http.StatusSeeOther)
	}

	comments, err := pullload.ListComments(r, page.PR.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	for _, comment := range comments {
		if comment.ID == commentID {
			page.Comment = comment
			break
		}
	}
	if page.Comment == nil {
		return pullerror.Error(sql.ErrNoRows)
	}
	if pr, err := pullload.PullByID(r, page.PR.ID); err == nil {
		page.PR = pr
	}
	return lweb.View("pulls.show", page).Fragment("pr_comment_append")
}
