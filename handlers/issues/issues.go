package issues

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/export"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type dependencies struct {
	hub *events.Hub
}

func handlersFrom(r *lweb.Request) *dependencies {
	s := services.From(r)
	return &dependencies{hub: s.Hub}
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
	Issues          []*models.Issue
	Labels          []*models.Label
	Filter          issueload.ListFilter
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
	Issue *models.Issue
}

type issueFormPage struct {
	layout.Base
	Heading     string
	Action      string
	SubmitLabel string
	Input       actions.IssueInput
	Labels      []*models.Label
	DetailURL   string
}

type issueDetailPage struct {
	layout.Base
	Issue        *models.Issue
	Comments     []*models.Comment
	Comment      *models.Comment
	CommentDraft string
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
			rule.Required.Message(uimessages.MessageText(f.lang, "TitleRequired")),
			rule.Max(inputlimits.MaxTitleRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "title"), inputlimits.MaxTitleRunes)),
		),
		rule.Field(&f.Body,
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
}

func (f *issueInput) actionInput() actions.IssueInput {
	in := actions.IssueInput{Title: f.Title, Body: f.Body, ExpectedVersion: f.Version}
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

func parseIssueListFilter(r *lweb.Request) issueload.ListFilter {
	q := r.URL.Query()
	f := issueload.ListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    1,
		PerPage: pager.DefaultListPerPage,
	}
	if rawStatus := q.Get("status"); rawStatus != "" {
		switch f.Status {
		case models.IssueStatusOpen, models.IssueStatusClosed, "all":
		default:
			f.Status = models.IssueStatusOpen
		}
	} else if len(issueload.ParseSearchQuery(f.Query).Statuses) == 0 {
		f.Status = models.IssueStatusOpen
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

func issueListURL(ws *models.Workspace, f issueload.ListFilter, explicitOpen bool) string {
	v := url.Values{}
	if f.Status != "" && (f.Status != models.IssueStatusOpen || explicitOpen) {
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

func issuePageURL(ws *models.Workspace, f issueload.ListFilter, page int) string {
	f.Page = page
	return issueListURL(ws, f, false)
}

func StatusURL(ws *models.Workspace, f issueload.ListFilter, status string) string {
	f.Status = status
	f.Page = 1
	return issueListURL(ws, f, f.Query != "")
}

func LabelURL(ws *models.Workspace, f issueload.ListFilter, labelID int64) string {
	f.LabelID = labelID
	f.Page = 1
	return issueListURL(ws, f, false)
}

func (h *dependencies) workspacePage(r *lweb.Request) (layout.Base, error) {
	base := layout.Resolve(r)
	ws, err := workspace.BySlug(r, r.PathValue("workspace"))
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "issues"
	base.Workspace = ws
	return base, nil
}

func (h *dependencies) listPage(r *lweb.Request) (issueListPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueListPage{}, err
	}
	ws := base.Workspace
	f := parseIssueListFilter(r)
	issues, total, err := issueload.ListIssues(r, ws.ID, f)
	if err != nil {
		return issueListPage{}, err
	}
	perPage := pager.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		issues, total, err = issueload.ListIssues(r, ws.ID, f)
		if err != nil {
			return issueListPage{}, err
		}
	}
	labels, err := labelload.Visible(r, ws.ID, models.LabelKindIssue, false)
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
			f.Status != models.IssueStatusOpen || f.Sort != "",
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

func (h *dependencies) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(resources.StaticURL("speculation-rules.json")))
}

func (h *dependencies) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.index", page).Fragment("issue-list")
}

func (h *dependencies) Events(r *lweb.Request) *lweb.Response {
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

func (h *dependencies) detailPage(r *lweb.Request) (issueDetailPage, error) {
	detail, err := issueload.Load(r)
	if err != nil {
		return issueDetailPage{}, err
	}
	comments, err := issueload.ListComments(r, detail.Issue.ID)
	if err != nil {
		return issueDetailPage{}, err
	}
	return issueDetailPage{Base: detail.Base, Issue: detail.Issue, Comments: comments}, nil
}

func (h *dependencies) Show(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", page)
}

func (h *dependencies) Markdown(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.Text(export.IssueMarkdown(page.Issue, page.Comments, page.Workspace.Slug)).
		WithHeader("Content-Type", "text/markdown; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("issue-%d.md", page.Issue.ID)))
}

func (h *dependencies) DetailEvents(r *lweb.Request) *lweb.Response {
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
	issue, err := issueload.IssueInWorkspace(r, base.Workspace.ID, id)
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

func (h *dependencies) ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.show", page).Fragment("issue_article")
}

func (h *dependencies) CommentsFragment(r *lweb.Request) *lweb.Response {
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

func (h *dependencies) formPage(r *lweb.Request, input actions.IssueInput, heading, action, submitLabel, detailURL string) (issueFormPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueFormPage{}, err
	}
	labels, err := labelload.Visible(r, base.Workspace.ID, models.LabelKindIssue, false)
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

func (h *dependencies) Create(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, actions.IssueInput{}, uimessages.MessageText(lang, "NewIssue"), "/w/"+r.PathValue("workspace")+"/issues", uimessages.MessageText(lang, "CreateIssue"), "")
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.form", page)
}

func (h *dependencies) createFormFragment(r *lweb.Request, input actions.IssueInput) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, input, uimessages.MessageText(lang, "NewIssue"), "/w/"+r.PathValue("workspace")+"/issues", uimessages.MessageText(lang, "CreateIssue"), "")
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("issues.form", page).Fragment("issue-form")
}

func (h *dependencies) createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form issueInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, issueOldInput(form), func() *lweb.Response {
		return h.createFormFragment(r, form.actionInput())
	})
}

func (h *dependencies) Store(r *lweb.Request) *lweb.Response {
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
	input := form.actionInput()
	issue, err := actions.CreateIssue(r, base.Workspace.ID, input, authorID)
	if err != nil {
		return workspace.Error(err)
	}

	detailURL := fmt.Sprintf("/w/%s/issues/%d", base.Workspace.Slug, issue.ID)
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

func (h *dependencies) editPage(r *lweb.Request) (issueFormPage, *models.Issue, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueFormPage{}, nil, sql.ErrNoRows
	}
	issue, err := issueload.IssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	input := actions.IssueInput{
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
		fmt.Sprintf(uimessages.MessageText(lang, "EditIssue"), issue.ID),
		detailURL+"/edit",
		uimessages.MessageText(lang, "BtnSaveChanges"),
		detailURL,
	)
	if err != nil {
		return issueFormPage{}, nil, err
	}
	return page, issue, nil
}

func (h *dependencies) Edit(r *lweb.Request) *lweb.Response {
	page, _, err := h.editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.form", page)
}

func (h *dependencies) editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form issueInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, issueOldInput(form), func() *lweb.Response {
		page, _, err := h.editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("issues.form", page).Fragment("issue-form")
	})
}

func (h *dependencies) Update(r *lweb.Request) *lweb.Response {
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

	input := form.actionInput()
	err = actions.UpdateIssue(r, issue.ID, input)
	if errors.Is(err, actions.ErrVersionConflict) {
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

func (h *dependencies) deletePage(r *lweb.Request) (issueDeletePage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueDeletePage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueDeletePage{}, sql.ErrNoRows
	}
	issue, err := issueload.IssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return issueDeletePage{}, err
	}
	return issueDeletePage{Base: base, Issue: issue}, nil
}

func (h *dependencies) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("issues.delete", page)
}

func (h *dependencies) Destroy(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteIssue(r, page.Issue.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/issues").WithStatus(http.StatusSeeOther)
}
