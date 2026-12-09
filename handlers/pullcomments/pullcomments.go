// Package pullcomments owns comments nested under a pull request.
package pullcomments

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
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
			rule.Required.Message(legacyweb.MessageText(f.lang, "BodyRequired")),
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
}

type detailPage struct {
	pullload.Detail
	Comments     []*store.PRComment
	Comment      *store.PRComment
	CommentDraft string
}

func detail(r *lweb.Request, st pullload.CommentStore) (detailPage, error) {
	loaded, err := pullload.Load(r, st)
	if err != nil {
		return detailPage{}, err
	}
	comments, err := st.ListPRComments(r, loaded.PR.ID)
	if err != nil {
		return detailPage{}, err
	}
	return detailPage{Detail: loaded, Comments: comments}, nil
}

func Store(r *lweb.Request) *lweb.Response {
	svc := services.From(r)
	st := svc.Store
	page, err := detail(r, st)
	if err != nil {
		return pullerror.Error(err)
	}
	form := createInput{lang: i18n.StateFrom(r.Context()).Lang}
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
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
		return lweb.Redirect(detailURL + "#comments").WithErrors(invalid).WithInput()
	}

	in := store.PRCommentInput{Body: strings.TrimSpace(form.Body)}
	if form.Path != "" {
		lineNo, _ := strconv.Atoi(form.Line)
		if err := gitrepo.ValidatePath(form.Path); err != nil || lineNo < 1 ||
			(form.Side != "" && form.Side != "right" && form.Side != "left") {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", nil)
		}
		side := form.Side
		if side == "" {
			side = "right"
		}
		from, to := pullgit.FilesRange(r.Context(), svc.Pulls, page.PR)
		changes, cherr := svc.Pulls.ChangedFiles(r.Context(), from, to)
		inDiff := false
		if cherr == nil {
			for _, change := range changes {
				if change.NewPath == form.Path || change.OldPath == form.Path {
					inDiff = true
					break
				}
			}
		}
		if cherr != nil || !inDiff {
			return apperror.Failure(http.StatusUnprocessableEntity, "ErrUnprocessableH", "ErrAnchorPath", nil)
		}
		in.Path, in.Line, in.Side = form.Path, lineNo, side
		anchorSHA := page.PR.HeadSHA
		if page.PR.Open() {
			if sha, err := svc.Pulls.RevParse(r.Context(), page.PR.HeadRef); err == nil {
				anchorSHA = sha
			}
		}
		in.AnchorSHA = anchorSHA
		snippetSHA := anchorSHA
		if side == "left" {
			snippetSHA = page.PR.MergeBaseSHA
			if page.PR.Open() {
				if mb, err := svc.Pulls.MergeBase(r.Context(), page.PR.BaseRef, page.PR.HeadRef); err == nil {
					snippetSHA = mb
				}
			}
		}
		if snippetSHA != "" {
			if snippet, _, err := svc.Pulls.Snippet(r.Context(), snippetSHA, form.Path, lineNo, 2); err == nil {
				in.DiffSnippet = snippet
			}
		}
	}

	var authorID int64
	if page.User != nil {
		authorID = page.User.ID
	}
	commentID, err := st.CreatePRComment(r, page.PR.ID, in, authorID)
	if err != nil {
		if errors.Is(err, store.ErrInvalidAnchor) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", err)
		}
		return pullerror.Error(err)
	}
	if !partial.Wants(r) {
		if in.Path != "" || form.Back == "files" {
			return lweb.Redirect(fmt.Sprintf("%s/files#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
		}
		return lweb.Redirect(fmt.Sprintf("%s#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
	}

	comments, err := st.ListPRComments(r, page.PR.ID)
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
		return pullerror.Error(store.ErrNotFound)
	}
	if pr, err := st.GetPullRequest(r, page.PR.ID); err == nil {
		page.PR = pr
	}
	return lweb.View("pulls.show", page).Fragment("pr_comment_append")
}
