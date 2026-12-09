// Package issuecomments owns comments nested under an issue.
package issuecomments

import (
	"errors"
	"fmt"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type detailPage struct {
	layout.Base
	Issue        *store.Issue
	Comments     []*store.Comment
	Comment      *store.Comment
	CommentDraft string
}

func loadDetail(r *lweb.Request, st services.Store) (detailPage, error) {
	detail, err := issueload.Load(r, st)
	if err != nil {
		return detailPage{}, err
	}
	comments, err := issueload.ListComments(r, detail.Issue.ID)
	if err != nil {
		return detailPage{}, err
	}
	return detailPage{Base: detail.Base, Issue: detail.Issue, Comments: comments}, nil
}

func legacyComment(comment *models.Comment, author *store.User) *store.Comment {
	out := &store.Comment{
		ID:        comment.ID,
		IssueID:   comment.IssueID,
		Body:      comment.Body,
		Version:   comment.Version,
		CreatedAt: comment.CreatedAt,
		Author:    author,
	}
	if comment.EditedAt != nil {
		out.EditedAt = *comment.EditedAt
	}
	out.Hidden = comment.HiddenAt != nil
	if comment.HiddenReason != nil {
		out.HiddenReason = *comment.HiddenReason
	}
	return out
}

func Store(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := loadDetail(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	form := comments.NewInput(i18n.StateFrom(r.Context()).Lang)
	detailURL := fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)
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
		return lweb.Redirect(detailURL + "#comments").WithErrors(invalid).WithInput()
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
		return lweb.Redirect(fmt.Sprintf("%s#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
	}

	issue, err := issueload.IssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Issue = issue
	page.Comment = legacyComment(comment, page.User)
	return lweb.View("issues.show", page).Fragment("issue_comment_append")
}

func editModel(page issueload.CommentDetail, lang string) comments.EditPage {
	detailURL := fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)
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
	page, err := issueload.LoadComment(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	return lweb.View("issues.comment_edit", editModel(page, lang))
}

func Update(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := issueload.LoadComment(r, st)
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
		if errors.Is(err, store.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	return draft.RedirectWithCleanup(editModel(page, lang).CancelURL, form.DraftKey)
}

func Delete(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := issueload.LoadComment(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)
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
	page, err := issueload.LoadComment(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteComment(r, page.Issue.ID, page.Comment.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)).WithStatus(http.StatusSeeOther)
}
