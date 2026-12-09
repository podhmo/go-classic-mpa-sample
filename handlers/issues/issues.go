package issues

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/comments"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

// Store is the persistence surface for the migrated issue list, detail,
// status toggle, flat-comment timeline, moderation, markdown export, and SSE slice.
type Persistence interface {
	layout.UserStore
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	ListIssues(context.Context, int64, store.ListFilter) ([]*store.Issue, int, error)
	ListLabels(context.Context, int64, string) ([]*store.Label, error)
	GetIssue(context.Context, int64) (*store.Issue, error)
	GetIssueInWorkspace(context.Context, int64, int64) (*store.Issue, error)
	CreateIssue(context.Context, int64, store.IssueInput, int64) (int64, error)
	UpdateIssue(context.Context, int64, store.IssueInput) error
	DeleteIssue(context.Context, int64) error
	SetIssueStatus(context.Context, int64, string) error
	ListComments(context.Context, int64) ([]*store.Comment, error)
	GetComment(context.Context, int64, int64) (*store.Comment, error)
	CreateComment(context.Context, int64, string, int64) (int64, error)
	UpdateCommentVersion(context.Context, int64, int64, string, int64) error
	DeleteComment(context.Context, int64, int64) error
	SetCommentHidden(context.Context, int64, int64, string) error
}

type Handlers struct {
	store Persistence
	hub   *events.Hub
}

func New(store Persistence, hub *events.Hub) *Handlers {
	return &Handlers{store: store, hub: hub}
}

func handlersFrom(r *lweb.Request) *Handlers {
	s := services.From(r)
	return &Handlers{store: s.Store, hub: s.Hub}
}

func Index(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Index(r)
}

func Create(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Create(r)
}

func Store(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Store(r)
}

func ListFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).ListFragment(r)
}

func Events(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Events(r)
}

func Show(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Show(r)
}

func Markdown(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Markdown(r)
}

func DetailEvents(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DetailEvents(r)
}

func ArticleFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).ArticleFragment(r)
}

func CommentsFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).CommentsFragment(r)
}

func UpdateStatus(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateStatus(r)
}

func StoreComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).StoreComment(r)
}

func EditComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).EditComment(r)
}

func UpdateComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateComment(r)
}

func DeleteComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DeleteComment(r)
}

func DestroyComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DestroyComment(r)
}

func HideComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).HideComment(r)
}

func UnhideComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UnhideComment(r)
}

func Edit(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Edit(r)
}

func Update(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Update(r)
}

func Delete(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Delete(r)
}

func Destroy(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Destroy(r)
}

type issueListPage struct {
	layout.Base
	Issues          []*store.Issue
	Labels          []*store.Label
	Filter          store.ListFilter
	Total           int
	Page            int
	TotalPages      int
	Pager           pager.Pager
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
	StatusExplicit  bool
	FragmentURL     string
}

type issueDeletePage struct {
	layout.Base
	Issue *store.Issue
}

type issueFormPage struct {
	layout.Base
	Heading     string
	Action      string
	SubmitLabel string
	Input       store.IssueInput
	Labels      []*store.Label
	DetailURL   string
}

type issueDetailPage struct {
	layout.Base
	Issue        *store.Issue
	Comments     []*store.Comment
	Comment      *store.Comment
	CommentDraft string
}

type issueCommentPage struct {
	layout.Base
	Issue   *store.Issue
	Comment *store.Comment
}

type issueInput struct {
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	LabelIDs []string `json:"label_id"`
	Version  int64    `json:"version"`
	DraftKey string   `json:"draft_key"`

	lang string
}

func (f *issueInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title,
			rule.Required.Message(legacyweb.MessageText(f.lang, "TitleRequired")),
			rule.Max(store.MaxTitleRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "title"), store.MaxTitleRunes)),
		),
		rule.Field(&f.Body,
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
}

func (f *issueInput) storeInput() store.IssueInput {
	in := store.IssueInput{Title: f.Title, Body: f.Body, ExpectedVersion: f.Version}
	for _, raw := range f.LabelIDs {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			in.LabelIDs = append(in.LabelIDs, id)
		}
	}
	return in
}

func issueOldInput(form issueInput) map[string]any {
	return map[string]any{
		"title":    form.Title,
		"body":     form.Body,
		"label_id": form.LabelIDs,
		"version":  form.Version,
	}
}

func parseIssueListFilter(r *lweb.Request) store.ListFilter {
	q := r.URL.Query()
	f := store.ListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    1,
		PerPage: store.DefaultListPerPage,
	}
	if rawStatus := q.Get("status"); rawStatus != "" {
		switch f.Status {
		case store.StatusOpen, store.StatusClosed, "all":
		default:
			f.Status = store.StatusOpen
		}
	} else if len(store.ParseIssueSearchQuery(f.Query).Statuses) == 0 {
		f.Status = store.StatusOpen
	}
	if f.Sort != "oldest" {
		f.Sort = ""
	}
	f.Page = pager.ParsePage(q.Get("page"))
	if v := q.Get("label"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			f.LabelID = id
		}
	}
	return f
}

func issueListURL(ws *store.Workspace, f store.ListFilter, explicitOpen bool) string {
	v := url.Values{}
	if f.Status != "" && (f.Status != store.StatusOpen || explicitOpen) {
		v.Set("status", f.Status)
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.LabelID != 0 {
		v.Set("label", strconv.FormatInt(f.LabelID, 10))
	}
	if f.Sort != "" {
		v.Set("sort", f.Sort)
	}
	if f.Page > 1 {
		v.Set("page", strconv.Itoa(f.Page))
	}
	if enc := v.Encode(); enc != "" {
		return "/w/" + ws.Slug + "/issues?" + enc
	}
	return "/w/" + ws.Slug + "/issues"
}

func issuePageURL(ws *store.Workspace, f store.ListFilter, page int) string {
	f.Page = page
	return issueListURL(ws, f, false)
}

func StatusURL(ws *store.Workspace, f store.ListFilter, status string) string {
	f.Status = status
	f.Page = 1
	return issueListURL(ws, f, f.Query != "")
}

func LabelURL(ws *store.Workspace, f store.ListFilter, labelID int64) string {
	f.LabelID = labelID
	f.Page = 1
	return issueListURL(ws, f, false)
}

func (h *Handlers) workspacePage(r *lweb.Request) (layout.Base, error) {
	base, err := layout.Resolve(r, h.store)
	if err != nil {
		return layout.Base{}, err
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "issues"
	base.Workspace = ws
	return base, nil
}

func (h *Handlers) listPage(r *lweb.Request) (issueListPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueListPage{}, err
	}
	ws := base.Workspace
	f := parseIssueListFilter(r)
	issues, total, err := h.store.ListIssues(r, ws.ID, f)
	if err != nil {
		return issueListPage{}, err
	}
	perPage := store.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		issues, total, err = h.store.ListIssues(r, ws.ID, f)
		if err != nil {
			return issueListPage{}, err
		}
	}
	labels, err := h.store.ListLabels(r, ws.ID, store.KindLabelIssue)
	if err != nil {
		return issueListPage{}, err
	}

	page := issueListPage{
		Base:       base,
		Issues:     issues,
		Labels:     labels,
		Filter:     f,
		Total:      total,
		Page:       f.Page,
		TotalPages: totalPages,
		Pager:      pager.New(f.Page, totalPages, func(page int) string { return issuePageURL(ws, f, page) }),
		HasActiveFilter: f.Query != "" || f.LabelID != 0 ||
			f.Status != store.StatusOpen || f.Sort != "",
		StatusExplicit: r.URL.Query().Get("status") != "",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = min(f.Page*perPage, total)
	}
	fragmentQuery := ""
	if idx := strings.Index(issueListURL(ws, f, page.StatusExplicit), "?"); idx >= 0 {
		fragmentQuery = issueListURL(ws, f, page.StatusExplicit)[idx:]
	}
	page.FragmentURL = "/w/" + ws.Slug + "/issues/fragments/list" + fragmentQuery
	return page, nil
}

func (h *Handlers) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(legacyweb.StaticURL("speculation-rules.json")))
}

func (h *Handlers) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.index", page).Fragment("issue-list")
}

func (h *Handlers) Events(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	ch, unsub := h.hub.Subscribe(events.IssuesTopic)
	return lweb.StreamEvents(func(send func(lweb.Event) error) error {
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
	})
}

func (h *Handlers) detailPage(r *lweb.Request) (issueDetailPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueDetailPage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueDetailPage{}, store.ErrNotFound
	}
	issue, err := h.store.GetIssue(r, id)
	if err != nil {
		return issueDetailPage{}, err
	}
	if issue.WorkspaceID != base.Workspace.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return issueDetailPage{}, store.ErrNotFound
		}
		real, err := h.store.WorkspaceByID(r, issue.WorkspaceID)
		if err != nil {
			return issueDetailPage{}, err
		}
		return issueDetailPage{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	comments, err := h.store.ListComments(r, issue.ID)
	if err != nil {
		return issueDetailPage{}, err
	}
	return issueDetailPage{Base: base, Issue: issue, Comments: comments}, nil
}

func (h *Handlers) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", page)
}

func (h *Handlers) Markdown(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.Text(export.IssueMarkdown(page.Issue, page.Comments, page.Workspace.Slug)).
		WithHeader("Content-Type", "text/markdown; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("issue-%d.md", page.Issue.ID)))
}

func (h *Handlers) DetailEvents(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	base, err := h.workspacePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return lweb.Abort(http.StatusNotFound)
	}
	issue, err := h.store.GetIssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return workspace.Error(err)
	}
	ch, unsub := h.hub.Subscribe(events.IssueTopic(issue.ID))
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

func (h *Handlers) UpdateStatus(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	var form struct {
		Status string `json:"status"`
	}
	if err := r.BindInto(&form); err != nil {
		return lweb.Fail(err)
	}
	if form.Status != store.StatusOpen && form.Status != store.StatusClosed {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrStatusValue", nil)
	}
	if err := h.store.SetIssueStatus(r, page.Issue.ID, form.Status); err != nil {
		return workspace.Error(err)
	}
	if !partial.Wants(r) {
		return lweb.Redirect(fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)).WithStatus(http.StatusSeeOther)
	}

	issue, err := h.store.GetIssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Issue = issue
	return lweb.View("issues.show", page).Fragment("issue_article")
}

func (h *Handlers) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", page).Fragment("issue_article")
}

func (h *Handlers) CommentsFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if raw, present := r.URL.Query()["ids"]; present {
		ids := map[int64]bool{}
		for _, part := range strings.Split(strings.Join(raw, ","), ",") {
			if part == "" {
				continue
			}
			id, err := strconv.ParseInt(part, 10, 64)
			if err != nil || id < 1 {
				return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
			}
			ids[id] = true
		}
		comments := page.Comments[:0]
		for _, comment := range page.Comments {
			if ids[comment.ID] {
				comments = append(comments, comment)
			}
		}
		page.Comments = comments
	}
	return lweb.View("issues.show", page).Fragment("issue_comments_update")
}

func (h *Handlers) StoreComment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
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
	commentID, err := h.store.CreateComment(r, page.Issue.ID, form.Body, authorID)
	if err != nil {
		return workspace.Error(err)
	}
	if !partial.Wants(r) {
		return lweb.Redirect(fmt.Sprintf("%s#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
	}

	issue, err := h.store.GetIssueInWorkspace(r, page.Workspace.ID, page.Issue.ID)
	if err != nil {
		return workspace.Error(err)
	}
	page.Issue = issue
	page.Comment = &store.Comment{
		ID:        commentID,
		IssueID:   page.Issue.ID,
		Body:      form.Body,
		Author:    page.User,
		CreatedAt: date.Now(r).UTC(),
	}
	return lweb.View("issues.show", page).Fragment("issue_comment_append")
}

func (h *Handlers) commentPage(r *lweb.Request) (issueCommentPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueCommentPage{}, err
	}
	issueID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || issueID <= 0 {
		return issueCommentPage{}, store.ErrNotFound
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return issueCommentPage{}, store.ErrNotFound
	}
	issue, err := h.store.GetIssueInWorkspace(r, base.Workspace.ID, issueID)
	if err != nil {
		return issueCommentPage{}, err
	}
	comment, err := h.store.GetComment(r, issue.ID, commentID)
	if err != nil {
		return issueCommentPage{}, err
	}
	return issueCommentPage{Base: base, Issue: issue, Comment: comment}, nil
}

func issueCommentEditModel(page issueCommentPage, lang string) comments.EditPage {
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

func (h *Handlers) EditComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	return lweb.View("issues.comment_edit", issueCommentEditModel(page, lang))
}

func (h *Handlers) UpdateComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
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
	if err := h.store.UpdateCommentVersion(r, page.Issue.ID, page.Comment.ID, form.Body, form.Version); err != nil {
		if errors.Is(err, store.ErrVersionConflict) {
			return lweb.Abort(http.StatusConflict)
		}
		return workspace.Error(err)
	}
	return draft.RedirectWithCleanup(issueCommentEditModel(page, lang).CancelURL, form.DraftKey)
}

func (h *Handlers) DeleteComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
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

func (h *Handlers) DestroyComment(r *lweb.Request) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := h.store.DeleteComment(r, page.Issue.ID, page.Comment.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect(fmt.Sprintf("/w/%s/issues/%d", page.Workspace.Slug, page.Issue.ID)).WithStatus(http.StatusSeeOther)
}

func (h *Handlers) HideComment(r *lweb.Request) *lweb.Response {
	return h.setCommentHidden(r, true)
}

func (h *Handlers) UnhideComment(r *lweb.Request) *lweb.Response {
	return h.setCommentHidden(r, false)
}

func (h *Handlers) setCommentHidden(r *lweb.Request, hide bool) *lweb.Response {
	page, err := h.commentPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	reason := ""
	if hide {
		var form struct {
			Reason string `json:"reason"`
		}
		if err := r.BindInto(&form); err != nil {
			return lweb.Fail(err)
		}
		reason = form.Reason
		if !store.ValidHideReason(reason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", nil)
		}
	}
	if err := h.store.SetCommentHidden(r, page.Issue.ID, page.Comment.ID, reason); err != nil {
		if errors.Is(err, store.ErrInvalidHideReason) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrHideReason", err)
		}
		return workspace.Error(err)
	}
	anchor := fmt.Sprintf("/w/%s/issues/%d#comment-%d", page.Workspace.Slug, page.Issue.ID, page.Comment.ID)
	if !partial.Wants(r) {
		return lweb.Redirect(anchor).WithStatus(http.StatusSeeOther)
	}
	comment, err := h.store.GetComment(r, page.Issue.ID, page.Comment.ID)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", viewdata.Dict("C", comment, "Workspace", page.Workspace)).Fragment("issue_comment")
}

func (h *Handlers) formPage(r *lweb.Request, input store.IssueInput, heading, action, submitLabel, detailURL string) (issueFormPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueFormPage{}, err
	}
	labels, err := h.store.ListLabels(r, base.Workspace.ID, store.KindLabelIssue)
	if err != nil {
		return issueFormPage{}, err
	}
	return issueFormPage{
		Base:        base,
		Heading:     heading,
		Action:      action,
		SubmitLabel: submitLabel,
		Input:       input,
		Labels:      labels,
		DetailURL:   detailURL,
	}, nil
}

func (h *Handlers) Create(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, store.IssueInput{}, legacyweb.MessageText(lang, "NewIssue"), "/w/"+r.PathValue("workspace")+"/issues", legacyweb.MessageText(lang, "CreateIssue"), "")
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.form", page)
}

func (h *Handlers) createFormFragment(r *lweb.Request, input store.IssueInput) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, input, legacyweb.MessageText(lang, "NewIssue"), "/w/"+r.PathValue("workspace")+"/issues", legacyweb.MessageText(lang, "CreateIssue"), "")
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.form", page).Fragment("issue-form")
}

func (h *Handlers) createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form issueInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, issueOldInput(form), func() *lweb.Response {
		return h.createFormFragment(r, form.storeInput())
	})
}

func (h *Handlers) Store(r *lweb.Request) *lweb.Response {
	base, err := h.workspacePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := issueInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := h.createFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}

	var authorID int64
	if base.User != nil {
		authorID = base.User.ID
	}
	input := form.storeInput()
	id, err := h.store.CreateIssue(r, base.Workspace.ID, input, authorID)
	if err != nil {
		return workspace.Error(err)
	}

	detailURL := fmt.Sprintf("/w/%s/issues/%d", base.Workspace.Slug, id)
	var res *lweb.Response
	if partial.Wants(r) {
		res = lweb.View("issues.form", issueFormPage{
			Base:      base,
			Input:     input,
			DetailURL: detailURL,
		}).Fragment("issue-created")
	} else {
		res = lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
	}
	if form.DraftKey != "" {
		res = res.WithCookie(&http.Cookie{
			Name:     "zatudan_draft_posted",
			Value:    form.DraftKey,
			Path:     "/",
			MaxAge:   30,
			SameSite: http.SameSiteLaxMode,
		})
	}
	return res
}

func (h *Handlers) editPage(r *lweb.Request) (issueFormPage, *store.Issue, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueFormPage{}, nil, store.ErrNotFound
	}
	issue, err := h.store.GetIssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	input := store.IssueInput{
		Title:           issue.Title,
		Body:            issue.Body,
		ExpectedVersion: issue.Version,
	}
	for _, label := range issue.Labels {
		input.LabelIDs = append(input.LabelIDs, label.ID)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/w/%s/issues/%d", base.Workspace.Slug, issue.ID)
	page, err := h.formPage(r, input,
		fmt.Sprintf(legacyweb.MessageText(lang, "EditIssue"), issue.ID),
		detailURL+"/edit",
		legacyweb.MessageText(lang, "BtnSaveChanges"),
		detailURL,
	)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	return page, issue, nil
}

func (h *Handlers) Edit(r *lweb.Request) *lweb.Response {
	page, _, err := h.editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.form", page)
}

func (h *Handlers) editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form issueInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, issueOldInput(form), func() *lweb.Response {
		page, _, err := h.editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("issues.form", page).Fragment("issue-form")
	})
}

func (h *Handlers) Update(r *lweb.Request) *lweb.Response {
	page, issue, err := h.editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := issueInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		if res := h.editFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}

	input := form.storeInput()
	err = h.store.UpdateIssue(r, issue.ID, input)
	if errors.Is(err, store.ErrVersionConflict) {
		return lweb.Abort(http.StatusConflict)
	}
	if err != nil {
		return workspace.Error(err)
	}

	var res *lweb.Response
	if partial.Wants(r) {
		page.Input = input
		res = lweb.View("issues.form", page).Fragment("issue-updated")
	} else {
		res = lweb.Redirect(page.DetailURL).WithStatus(http.StatusSeeOther)
	}
	if form.DraftKey != "" {
		res = res.WithCookie(&http.Cookie{
			Name:     "zatudan_draft_posted",
			Value:    form.DraftKey,
			Path:     "/",
			MaxAge:   30,
			SameSite: http.SameSiteLaxMode,
		})
	}
	return res
}

func (h *Handlers) deletePage(r *lweb.Request) (issueDeletePage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueDeletePage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueDeletePage{}, store.ErrNotFound
	}
	issue, err := h.store.GetIssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return issueDeletePage{}, err
	}
	return issueDeletePage{Base: base, Issue: issue}, nil
}

func (h *Handlers) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.delete", page)
}

func (h *Handlers) Destroy(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := h.store.DeleteIssue(r, page.Issue.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/issues").WithStatus(http.StatusSeeOther)
}
