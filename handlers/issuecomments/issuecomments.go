// Package issuecomments owns comments nested under an issue.
package issuecomments

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type detailPage struct {
	layout.Base
	Issue        *models.Issue
	Comments     []*models.Comment
	Comment      *models.Comment
	CommentDraft string
}

func loadDetail(r *lweb.Request) (detailPage, error) {
	detail, err := issueload.Load(r)
	if err != nil {
		return detailPage{}, err
	}
	comments, err := issueload.ListComments(r, detail.Issue.ID)
	if err != nil {
		return detailPage{}, err
	}
	return detailPage{Base: detail.Base, Issue: detail.Issue, Comments: comments}, nil
}

func Store(r *lweb.Request) *lweb.Response {
	page, err := loadDetail(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := comments.NewInput(i18n.StateFrom(r.Context()).Lang)
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.InvalidForm(r, partial.ValidationInputError(err), map[string]any{"body": form.Body}, func() *lweb.Response {
			page.CommentDraft = form.Body
			return lweb.View("issues.show", page).Fragment("issue_comment_form")
		}); res != nil {
			return res
		}
		invalid := partial.ValidationInputError(err)
		if invalid == nil {
			return lweb.Fail(err)
		}
		return lweb.Redirect(detailURL).WithFragment("comments").WithErrors(invalid).WithInput()
	}

	var authorID int64
	if page.User != nil {
		authorID = page.User.ID
	}
	comment, err := actions.CreateComment(r, page.Issue.ID, form.Body, authorID)
	if err != nil {
		return workspace.Error(err)
	}
	commentID := comment.ID
	if !partial.Wants(r) {
		res := lweb.Redirect(detailURL).WithFragment(fmt.Sprintf("comment-%d", commentID)).WithStatus(http.StatusSeeOther)
		if inertiaexp.IsVisit(r) {
			lang := i18n.StateFrom(r.Context()).Lang
			res.With("notice", uimessages.MessageText(lang, "JSCommentPosted")).
				With("notice_id", time.Now().UnixNano())
		}
		return draft.WithCookie(res, form.DraftKey)
	}

	issue, err := issueload.IssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Issue = issue
	comment.Author = page.User
	page.Comment = comment
	return lweb.View("issues.show", page).Fragment("issue_comment_append")
}

func editModel(r *lweb.Request, page issueload.CommentDetail, lang string) (comments.EditPage, error) {
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return comments.EditPage{}, err
	}
	action, err := routepath.Path(r, "issues.comments.update", "workspace", page.Workspace, "id", page.Issue.ID, "cid", page.Comment.ID)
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
	page, err := issueload.LoadComment(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	model, err := editModel(r, page, lang)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.comment_edit", model)
}

func Update(r *lweb.Request) *lweb.Response {
	page, err := issueload.LoadComment(r)
	if err != nil {
		return workspace.Error(err)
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
	if err := actions.UpdateComment(r, page.Issue.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, actions.ErrVersionConflict) {
			if inertiaexp.IsVisit(r) {
				detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
				if err != nil {
					return lweb.Fail(err)
				}
				return lweb.Redirect(detailURL).
					WithError("body", uimessages.MessageText(lang, "JSVersionConflict")).
					WithInput()
			}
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
	page, err := issueload.LoadComment(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	action, err := routepath.Path(r, "issues.comments.destroy", "workspace", page.Workspace, "id", page.Issue.ID, "cid", page.Comment.ID)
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
	page, err := issueload.LoadComment(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteComment(r, page.Issue.ID, page.Comment.ID); err != nil {
		return workspace.Error(err)
	}
	detailURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
}
