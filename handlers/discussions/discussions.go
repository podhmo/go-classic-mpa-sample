package discussions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

// Store is the read/write surface for the migrated discussion
// list, detail, threaded posts, moderation, markdown export, and SSE slice.
type Persistence interface {
	layout.UserStore
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	ListDiscussions(context.Context, int64, store.DiscussionListFilter) ([]*store.Discussion, int, error)
	ListDiscussionCategories(context.Context) ([]*store.DiscussionCategory, error)
	GetDiscussion(context.Context, int64) (*store.Discussion, error)
	DeleteDiscussion(context.Context, int64) error
	ListLabels(context.Context, int64, string) ([]*store.Label, error)
	CreateDiscussion(context.Context, int64, store.DiscussionInput, int64) (int64, error)
	UpdateDiscussion(context.Context, int64, store.DiscussionInput) error
	ListDiscussionThreads(context.Context, int64) ([]*store.DiscussionThread, error)
	CreateDiscussionThread(context.Context, int64, string, int64) (int64, error)
	CreateDiscussionComment(context.Context, int64, int64, string, int64) (int64, error)
	SetThreadAnswer(context.Context, int64, int64, bool) error
	UpdateDiscussionThreadVersion(context.Context, int64, int64, string, int64) error
	DeleteDiscussionThread(context.Context, int64, int64) error
	SetDiscussionThreadHidden(context.Context, int64, int64, string) error
	UpdateDiscussionCommentVersion(context.Context, int64, int64, int64, string, int64) error
	DeleteDiscussionComment(context.Context, int64, int64, int64) error
	SetDiscussionCommentHidden(context.Context, int64, int64, int64, string) error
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

func Edit(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Edit(r)
}

func Update(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Update(r)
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

func ThreadsFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).ThreadsFragment(r)
}

func RepliesFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).RepliesFragment(r)
}

func StorePost(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).StorePost(r)
}

func UpdateAnswer(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateAnswer(r)
}

func EditThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).EditThread(r)
}

func UpdateThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateThread(r)
}

func DeleteThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DeleteThread(r)
}

func DestroyThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DestroyThread(r)
}

func HideThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).HideThread(r)
}

func UnhideThread(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UnhideThread(r)
}

func EditReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).EditReply(r)
}

func UpdateReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateReply(r)
}

func DeleteReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DeleteReply(r)
}

func DestroyReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).DestroyReply(r)
}

func HideReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).HideReply(r)
}

func UnhideReply(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UnhideReply(r)
}

func Delete(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Delete(r)
}

func Destroy(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Destroy(r)
}

type discussionListPage struct {
	layout.Base
	Discussions     []*store.Discussion
	Categories      []*store.DiscussionCategory
	Filter          store.DiscussionListFilter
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
	Discussion *store.Discussion
}

type discussionFormPage struct {
	layout.Base
	Heading     string
	Action      string
	SubmitLabel string
	Input       store.DiscussionInput
	Categories  []*store.DiscussionCategory
	Labels      []*store.Label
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
	categoryRequired := legacyweb.MessageText(f.lang, "CategoryRequired")
	return validation.For(f,
		rule.Field(&f.Title,
			rule.Required.Message(legacyweb.MessageText(f.lang, "TitleRequired")),
			rule.Max(store.MaxTitleRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "title"), store.MaxTitleRunes)),
		),
		rule.Field(&f.Body,
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
		rule.Field(&f.CategoryID,
			rule.Required.Message(categoryRequired),
			rule.Min(1).Message(categoryRequired),
		),
	)
}

func (f *discussionInput) storeInput() store.DiscussionInput {
	in := store.DiscussionInput{Title: f.Title, Body: f.Body, ExpectedVersion: f.Version}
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

func parseDiscussionListFilter(r *lweb.Request) store.DiscussionListFilter {
	q := r.URL.Query()
	f := store.DiscussionListFilter{
		CategorySlug: q.Get("category"),
		Answered:     q.Get("answered"),
		Query:        strings.TrimSpace(q.Get("q")),
		Sort:         q.Get("sort"),
		Page:         1,
		PerPage:      store.DefaultListPerPage,
	}
	if f.Answered != "yes" && f.Answered != "no" {
		f.Answered = ""
	}
	if f.Sort != "oldest" {
		f.Sort = ""
	}
	f.Page = pager.ParsePage(q.Get("page"))
	return f
}

func discussionListURL(ws *store.Workspace, f store.DiscussionListFilter) string {
	v := url.Values{}
	if f.CategorySlug != "" {
		v.Set("category", f.CategorySlug)
	}
	if f.Answered != "" {
		v.Set("answered", f.Answered)
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Sort != "" {
		v.Set("sort", f.Sort)
	}
	if f.Page > 1 {
		v.Set("page", strconv.Itoa(f.Page))
	}
	if enc := v.Encode(); enc != "" {
		return "/w/" + ws.Slug + "/discussions?" + enc
	}
	return "/w/" + ws.Slug + "/discussions"
}

func discussionPageURL(ws *store.Workspace, f store.DiscussionListFilter, page int) string {
	f.Page = page
	return discussionListURL(ws, f)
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
	base.Section = "discussions"
	base.Workspace = ws
	return base, nil
}

func (h *Handlers) listPage(r *lweb.Request) (discussionListPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionListPage{}, err
	}
	ws := base.Workspace
	f := parseDiscussionListFilter(r)
	discussions, total, err := h.store.ListDiscussions(r, ws.ID, f)
	if err != nil {
		return discussionListPage{}, err
	}
	perPage := store.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		discussions, total, err = h.store.ListDiscussions(r, ws.ID, f)
		if err != nil {
			return discussionListPage{}, err
		}
	}
	categories, err := h.store.ListDiscussionCategories(r)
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
		Pager:       pager.New(f.Page, totalPages, func(page int) string { return discussionPageURL(ws, f, page) }),
		HasActiveFilter: f.Query != "" || f.CategorySlug != "" ||
			f.Answered != "" || f.Sort != "",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = min(f.Page*perPage, total)
	}
	fragmentQuery := ""
	if idx := strings.Index(discussionListURL(ws, f), "?"); idx >= 0 {
		fragmentQuery = discussionListURL(ws, f)[idx:]
	}
	page.FragmentURL = "/w/" + ws.Slug + "/discussions/fragments/list" + fragmentQuery
	return page, nil
}

func (h *Handlers) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(legacyweb.StaticURL("speculation-rules.json")))
}

func (h *Handlers) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.index", page).Fragment("discussion-list")
}

func (h *Handlers) Events(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	ch, unsub := h.hub.Subscribe(events.DiscussionsTopic)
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

func (h *Handlers) formPage(r *lweb.Request, input store.DiscussionInput, heading, action, submitLabel, detailURL string) (discussionFormPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionFormPage{}, err
	}
	categories, err := h.store.ListDiscussionCategories(r)
	if err != nil {
		return discussionFormPage{}, err
	}
	labels, err := h.store.ListLabels(r, base.Workspace.ID, store.KindLabelDiscussion)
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

func (h *Handlers) Create(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, store.DiscussionInput{}, legacyweb.MessageText(lang, "NewDiscussion"), "/w/"+r.PathValue("workspace")+"/discussions", legacyweb.MessageText(lang, "CreateDiscussion"), "")
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.form", page)
}

func (h *Handlers) createFormFragment(r *lweb.Request, input store.DiscussionInput) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	page, err := h.formPage(r, input, legacyweb.MessageText(lang, "NewDiscussion"), "/w/"+r.PathValue("workspace")+"/discussions", legacyweb.MessageText(lang, "CreateDiscussion"), "")
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("discussions.form", page).Fragment("discussion-form")
}

func (h *Handlers) createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form discussionInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, discussionOldInput(form), func() *lweb.Response {
		return h.createFormFragment(r, form.storeInput())
	})
}

func (h *Handlers) Store(r *lweb.Request) *lweb.Response {
	base, err := h.workspacePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := discussionInput{lang: i18n.StateFrom(r.Context()).Lang}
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
	id, err := h.store.CreateDiscussion(r, base.Workspace.ID, input, authorID)
	if errors.Is(err, store.ErrInvalidCategory) {
		message := legacyweb.MessageText(form.lang, "CategoryRequired")
		if res := h.createFormInvalid(r, partial.InputError("category_id", message), form); res != nil {
			return res
		}
		return lweb.Invalid("category_id", message)
	}
	if err != nil {
		return lweb.Fail(err)
	}

	detailURL := fmt.Sprintf("/w/%s/discussions/%d", base.Workspace.Slug, id)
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

func (h *Handlers) editPage(r *lweb.Request) (discussionFormPage, *store.Discussion, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return discussionFormPage{}, nil, store.ErrNotFound
	}
	discussion, err := h.store.GetDiscussion(r, id)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	if discussion.WorkspaceID != base.Workspace.ID {
		return discussionFormPage{}, nil, store.ErrNotFound
	}
	input := store.DiscussionInput{
		Title:           discussion.Title,
		Body:            discussion.Body,
		CategoryID:      discussion.Category.ID,
		ExpectedVersion: discussion.Version,
	}
	for _, label := range discussion.Labels {
		input.LabelIDs = append(input.LabelIDs, label.ID)
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/w/%s/discussions/%d", base.Workspace.Slug, discussion.ID)
	page, err := h.formPage(r, input,
		fmt.Sprintf(legacyweb.MessageText(lang, "EditDiscussion"), discussion.ID),
		detailURL+"/edit",
		legacyweb.MessageText(lang, "BtnSaveChanges"),
		detailURL,
	)
	if err != nil {
		return discussionFormPage{}, nil, err
	}
	return page, discussion, nil
}

func (h *Handlers) Edit(r *lweb.Request) *lweb.Response {
	page, _, err := h.editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.form", page)
}

func (h *Handlers) editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form discussionInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, discussionOldInput(form), func() *lweb.Response {
		page, _, err := h.editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("discussions.form", page).Fragment("discussion-form")
	})
}

func (h *Handlers) Update(r *lweb.Request) *lweb.Response {
	page, discussion, err := h.editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := discussionInput{lang: i18n.StateFrom(r.Context()).Lang}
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
	err = h.store.UpdateDiscussion(r, discussion.ID, input)
	if errors.Is(err, store.ErrInvalidCategory) {
		message := legacyweb.MessageText(form.lang, "CategoryRequired")
		if res := h.editFormInvalid(r, partial.InputError("category_id", message), form); res != nil {
			return res
		}
		return lweb.Invalid("category_id", message)
	}
	if errors.Is(err, store.ErrVersionConflict) {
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

func (h *Handlers) deletePage(r *lweb.Request) (discussionDeletePage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionDeletePage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return discussionDeletePage{}, store.ErrNotFound
	}
	discussion, err := h.store.GetDiscussion(r, id)
	if err != nil {
		return discussionDeletePage{}, err
	}
	if discussion.WorkspaceID != base.Workspace.ID {
		return discussionDeletePage{}, store.ErrNotFound
	}
	return discussionDeletePage{Base: base, Discussion: discussion}, nil
}

func (h *Handlers) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("discussions.delete", page)
}

func (h *Handlers) Destroy(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspace.Error(err)
	}
	if err := h.store.DeleteDiscussion(r, page.Discussion.ID); err != nil {
		return workspace.Error(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/discussions").WithStatus(http.StatusSeeOther)
}
