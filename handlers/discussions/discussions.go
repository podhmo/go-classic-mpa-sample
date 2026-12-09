package discussions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type discussionListPage struct {
	layout.Base
	Discussions     []*models.Discussion
	Categories      []*models.DiscussionCategory
	Filter          discussionload.ListFilter
	Total           int
	Page            int
	TotalPages      int
	Pager           pager.Pager
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
	FragmentURL     string
}

type discussionDeletePage struct {
	layout.Base
	Discussion *models.Discussion
}

type discussionFormPage struct {
	layout.Base
	Heading     string
	Action      string
	SubmitLabel string
	Input       actions.DiscussionInput
	Categories  []*models.DiscussionCategory
	Labels      []*models.Label
	DetailURL   string
}

type discussionInput struct {
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	CategoryID *int64   `json:"category_id"`
	LabelIDs   []string `json:"label_id"`
	Version    int64    `json:"version"`
	DraftKey   string   `json:"draft_key"`

	lang string
}

func (f *discussionInput) Rules() validation.Rules {
	categoryRequired := uimessages.MessageText(f.lang, "CategoryRequired")
	return validation.For(f,
		rule.Field(&f.Title,
			rule.Required.Message(uimessages.MessageText(f.lang, "TitleRequired")),
			rule.Max(inputlimits.MaxTitleRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "title"), inputlimits.MaxTitleRunes)),
		),
		rule.Field(&f.Body,
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
		rule.Field(&f.CategoryID,
			rule.Required.Message(categoryRequired),
			rule.Min(1).Message(categoryRequired),
		),
	)
}

func (f *discussionInput) actionInput() actions.DiscussionInput {
	in := actions.DiscussionInput{Title: f.Title, Body: f.Body, ExpectedVersion: f.Version}
	if f.CategoryID != nil {
		in.CategoryID = *f.CategoryID
	}
	for _, raw := range f.LabelIDs {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			in.LabelIDs = append(in.LabelIDs, id)
		}
	}
	return in
}

func discussionOldInput(form discussionInput) map[string]any {
	categoryID := ""
	if form.CategoryID != nil {
		categoryID = strconv.FormatInt(*form.CategoryID, 10)
	}
	return map[string]any{
		"title":       form.Title,
		"body":        form.Body,
		"category_id": categoryID,
		"label_id":    form.LabelIDs,
		"version":     form.Version,
	}
}

type discussionListQuery struct {
	CategorySlug string `json:"category"`
	Answered     string `json:"answered"`
	Query        string `json:"q"`
	Sort         string `json:"sort"`
	Page         int    `json:"page"`
}

func (q *discussionListQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Answered, rule.In("yes", "no")),
		rule.Field(&q.Sort, rule.In("oldest")),
		rule.Field(&q.Page, rule.Min(1), rule.Max(pager.MaxListPage)),
	)
}

func parseDiscussionListFilter(r *lweb.Request) (discussionload.ListFilter, error) {
	query := discussionListQuery{Page: 1}
	if err := r.QueryInto(&query); err != nil {
		return discussionload.ListFilter{}, err
	}
	return discussionload.ListFilter{
		CategorySlug: query.CategorySlug,
		Answered:     query.Answered,
		Query:        strings.TrimSpace(query.Query),
		Sort:         query.Sort,
		Page:         query.Page,
		PerPage:      pager.DefaultListPerPage,
	}, nil
}

func discussionListURL(ctx context.Context, ws *models.Workspace, f discussionload.ListFilter) string {
	params := urls.Params{"workspace": ws.Slug}
	if f.CategorySlug != "" {
		params["category"] = f.CategorySlug
	}
	if f.Answered != "" {
		params["answered"] = f.Answered
	}
	if f.Query != "" {
		params["q"] = f.Query
	}
	if f.Sort != "" {
		params["sort"] = f.Sort
	}
	if f.Page > 1 {
		params["page"] = f.Page
	}
	return routepath.MustPath(ctx, "discussions.index", params)
}

func discussionPageURL(ctx context.Context, ws *models.Workspace, f discussionload.ListFilter, page int) string {
	f.Page = page
	return discussionListURL(ctx, ws, f)
}

func workspacePage(r *lweb.Request) (layout.Base, error) {
	base := layout.Resolve(r)
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "discussions"
	base.Workspace = ws
	return base, nil
}

func listPage(r *lweb.Request) (discussionListPage, error) {
	base, err := workspacePage(r)
	if err != nil {
		return discussionListPage{}, err
	}
	ws := base.Workspace
	f, err := parseDiscussionListFilter(r)
	if err != nil {
		return discussionListPage{}, err
	}
	discussions, total, err := discussionload.ListDiscussions(r, ws.ID, f)
	if err != nil {
		return discussionListPage{}, err
	}
	perPage := pager.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		discussions, total, err = discussionload.ListDiscussions(r, ws.ID, f)
		if err != nil {
			return discussionListPage{}, err
		}
	}
	categories, err := discussionload.ListCategories(r)
	if err != nil {
		return discussionListPage{}, err
	}

	page := discussionListPage{
		Base:        base,
		Discussions: discussions,
		Categories:  categories,
		Filter:      f,
		Total:       total,
		Page:        f.Page,
		TotalPages:  totalPages,
		Pager:       pager.New(f.Page, totalPages, func(page int) string { return discussionPageURL(r, ws, f, page) }),
		HasActiveFilter: f.Query != "" || f.CategorySlug != "" ||
			f.Answered != "" || f.Sort != "",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = min(f.Page*perPage, total)
	}
	fragmentQuery := ""
	if idx := strings.Index(discussionListURL(r, ws, f), "?"); idx >= 0 {
		fragmentQuery = discussionListURL(r, ws, f)[idx:]
	}
	page.FragmentURL = routepath.MustPath(r, "discussions.fragments.list", "workspace", ws.Slug) + fragmentQuery
	return page, nil
}

func Index(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(resources.StaticURL("speculation-rules.json")))
}

func ListFragment(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.index", page).Fragment("discussion-list")
}

func Events(r *lweb.Request) *lweb.Response {
	hub := services.From(r).Hub
	if hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	ch, unsub := hub.Subscribe(liveupdates.DiscussionsTopic)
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

func discussionCollectionPath(r *lweb.Request) (string, error) {
	return routepath.Path(r, "discussions.store", "workspace", r.PathValue("workspace"))
}

func discussionDetailPath(r *lweb.Request, workspaceSlug string, discussionID int64) (string, error) {
	return routepath.Path(r, "discussions.show", "workspace", workspaceSlug, "id", discussionID)
}

func formPage(r *lweb.Request, input actions.DiscussionInput, heading, action, submitLabel, detailURL string) (discussionFormPage, error) {
	base, err := workspacePage(r)
	if err != nil {
		return discussionFormPage{}, err
	}
	categories, err := discussionload.ListCategories(r)
	if err != nil {
		return discussionFormPage{}, err
	}
	labels, err := labelload.Visible(r, base.Workspace.ID, models.LabelKindDiscussion, false)
	if err != nil {
		return discussionFormPage{}, err
	}
	return discussionFormPage{
		Base:        base,
		Heading:     heading,
		Action:      action,
		SubmitLabel: submitLabel,
		Input:       input,
		Categories:  categories,
		Labels:      labels,
		DetailURL:   detailURL,
	}, nil
}

func Create(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	action, err := discussionCollectionPath(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page, err := formPage(r, actions.DiscussionInput{}, uimessages.MessageText(lang, "NewDiscussion"), action, uimessages.MessageText(lang, "CreateDiscussion"), "")
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.form", page)
}

func createFormFragment(r *lweb.Request, input actions.DiscussionInput) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	action, err := discussionCollectionPath(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page, err := formPage(r, input, uimessages.MessageText(lang, "NewDiscussion"), action, uimessages.MessageText(lang, "CreateDiscussion"), "")
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("discussions.form", page).Fragment("discussion-form")
}

func createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form discussionInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, discussionOldInput(form), func() *lweb.Response {
		return createFormFragment(r, form.actionInput())
	})
}

func Store(r *lweb.Request) *lweb.Response {
	base, err := workspacePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := discussionInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := createFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}

	var authorID int64
	if base.User != nil {
		authorID = base.User.ID
	}
	input := form.actionInput()
	discussion, err := actions.CreateDiscussion(r, base.Workspace.ID, input, authorID)
	if errors.Is(err, actions.ErrInvalidCategory) {
		message := uimessages.MessageText(form.lang, "CategoryRequired")
		if res := createFormInvalid(r, partial.InputError("category_id", message), form); res != nil {
			return res
		}
		return lweb.Invalid("category_id", message)
	}
	if err != nil {
		return lweb.Fail(err)
	}

	detailURL, err := discussionDetailPath(r, base.Workspace.Slug, discussion.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	var res *lweb.Response
	if partial.Wants(r) {
		res = lweb.View("discussions.form", discussionFormPage{
			Base:      base,
			Input:     input,
			DetailURL: detailURL,
		}).Fragment("discussion-created")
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

func editPage(r *lweb.Request) (discussionFormPage, *models.Discussion, error) {
	base, err := workspacePage(r)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	discussion, err := discussionload.DiscussionFromRouteInWorkspace(r, base.Workspace.ID)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	input := actions.DiscussionInput{
		Title:           discussion.Title,
		Body:            discussion.Body,
		CategoryID:      discussion.CategoryID,
		ExpectedVersion: discussion.Version,
	}
	for _, label := range discussion.Labels {
		input.LabelIDs = append(input.LabelIDs, label.ID)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL, err := discussionDetailPath(r, base.Workspace.Slug, discussion.ID)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	editURL, err := routepath.Path(r, "discussions.update", "workspace", base.Workspace.Slug, "id", discussion.ID)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	page, err := formPage(r, input,
		fmt.Sprintf(uimessages.MessageText(lang, "EditDiscussion"), discussion.ID),
		editURL,
		uimessages.MessageText(lang, "BtnSaveChanges"),
		detailURL,
	)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	return page, discussion, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	page, _, err := editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.form", page)
}

func editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form discussionInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, discussionOldInput(form), func() *lweb.Response {
		page, _, err := editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("discussions.form", page).Fragment("discussion-form")
	})
}

func Update(r *lweb.Request) *lweb.Response {
	page, discussion, err := editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := discussionInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		if res := editFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}

	input := form.actionInput()
	err = actions.UpdateDiscussion(r, discussion.ID, input)
	if errors.Is(err, actions.ErrInvalidCategory) {
		message := uimessages.MessageText(form.lang, "CategoryRequired")
		if res := editFormInvalid(r, partial.InputError("category_id", message), form); res != nil {
			return res
		}
		return lweb.Invalid("category_id", message)
	}
	if errors.Is(err, actions.ErrVersionConflict) {
		return lweb.Abort(http.StatusConflict)
	}
	if err != nil {
		return workspace.Error(err)
	}

	var res *lweb.Response
	if partial.Wants(r) {
		page.Input = input
		res = lweb.View("discussions.form", page).Fragment("discussion-created")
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

func deletePage(r *lweb.Request) (discussionDeletePage, error) {
	base, err := workspacePage(r)
	if err != nil {
		return discussionDeletePage{}, err
	}
	discussion, err := discussionload.DiscussionFromRouteInWorkspace(r, base.Workspace.ID)
	if err != nil {
		return discussionDeletePage{}, err
	}
	return discussionDeletePage{Base: base, Discussion: discussion}, nil
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.delete", page)
}

func Destroy(r *lweb.Request) *lweb.Response {
	page, err := deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := actions.DeleteDiscussion(r, page.Discussion.ID); err != nil {
		return workspace.Error(err)
	}
	collectionURL, err := routepath.Path(r, "discussions.index", "workspace", page.Workspace.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(collectionURL).WithStatus(http.StatusSeeOther)
}
