package pulls

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Persistence interface {
	layout.UserStore
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	ListPullRequests(context.Context, store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(context.Context, int64) (*store.PullRequest, error)
	CreatePullRequest(context.Context, store.PRInput, int64, func(int64) error) (int64, error)
	UpdatePullRequest(context.Context, int64, store.PRInput) error
	ClosePullRequest(context.Context, int64, string, string) error
	ReopenPullRequest(context.Context, int64) error
	ReserveMerge(context.Context, int64) (int64, error)
	ReleaseMerge(context.Context, int64, int64) error
	MarkMergedWithReservation(context.Context, int64, store.PRMergeInfo, int64) error
	ListPRComments(context.Context, int64) ([]*store.PRComment, error)
	CreatePRComment(context.Context, int64, store.PRCommentInput, int64) (int64, error)
	UpdatePRCommentVersion(context.Context, int64, int64, string, int64) error
	DeletePRComment(context.Context, int64, int64) error
	SetPRCommentHidden(context.Context, int64, int64, string) error
}

type PullRepo interface {
	Refs(context.Context) ([]gitrepo.RefName, error)
	CurrentBranch(context.Context) (string, error)
	NormalizeRef(context.Context, string) (string, error)
	RevParse(context.Context, string) (string, error)
	RevParsePair(context.Context, string, string) (string, string, error)
	Log(context.Context, string, string) ([]gitrepo.Commit, error)
	CheckMergeResolved(context.Context, string, string) (*gitrepo.MergeCheck, error)
	MergeBase(context.Context, string, string) (string, error)
	CheckMerge(context.Context, string, string) (*gitrepo.MergeCheck, error)
	Merge(context.Context, string, string, gitrepo.MergeMethod, string) (*gitrepo.MergeResult, error)
	UpdatePin(context.Context, int64, string) error
	RepairPin(context.Context, int64, string, string) error
	ChangedFiles(context.Context, string, string) ([]gitrepo.FileChange, error)
	Diff(context.Context, string, string, ...string) (string, bool, error)
	Snippet(context.Context, string, string, int, int) (string, int, error)
	PinRepairState(context.Context, int64, string) (bool, string, error)
	PinHead(context.Context, int64, string) error
}

type Handlers struct {
	store Persistence
	repo  PullRepo
	hub   *events.Hub
}

func New(store Persistence, repo PullRepo, hub *events.Hub) *Handlers {
	return &Handlers{store: store, repo: repo, hub: hub}
}

func handlersFrom(r *lweb.Request) *Handlers {
	s := services.From(r)
	return &Handlers{store: s.Store, repo: s.Pulls, hub: s.Hub}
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

func Show(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Show(r)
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

func Files(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Files(r)
}

func StoreComment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).StoreComment(r)
}

func UpdateStatus(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).UpdateStatus(r)
}

func RepairPin(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).RepairPin(r)
}

func MergeForm(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).MergeForm(r)
}

func Merge(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Merge(r)
}

func Edit(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Edit(r)
}

func Update(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Update(r)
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

type pullListPage struct {
	layout.Base
	Filter          store.PRListFilter
	Pulls           []*store.PullRequest
	Total           int
	Page            int
	TotalPages      int
	Pager           pager.Pager
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
}

type pullFormPage struct {
	layout.Base
	Heading     string
	Action      string
	SubmitLabel string
	CancelURL   string
	PR          *store.PullRequest
	Refs        []gitrepo.RefName
	Current     string
	Input       store.PRInput
}

type pullInput struct {
	Base     string `json:"base"`
	Head     string `json:"head"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Version  int64  `json:"version"`
	DraftKey string `json:"draft_key"`

	lang string
}

func (f *pullInput) Rules() validation.Rules {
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

func pullOldInput(form pullInput) map[string]any {
	return map[string]any{
		"base":      form.Base,
		"head":      form.Head,
		"title":     form.Title,
		"body":      form.Body,
		"version":   form.Version,
		"draft_key": form.DraftKey,
	}
}

func parsePullListFilter(r *lweb.Request) (store.PRListFilter, bool) {
	q := r.URL.Query()
	f := store.PRListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    pager.ParsePage(q.Get("page")),
		PerPage: store.DefaultListPerPage,
	}
	switch f.Status {
	case "":
		f.Status = store.PRStatusOpen
	case store.PRStatusOpen, store.PRStatusClosed, store.PRStatusMerged, "all":
	default:
		return f, false
	}
	if f.Sort != "oldest" {
		f.Sort = "newest"
	}
	return f, true
}

func pullListURL(f store.PRListFilter, page int) string {
	v := url.Values{}
	v.Set("status", f.Status)
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	v.Set("sort", f.Sort)
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return "/pulls?" + v.Encode()
}

func StatusURL(f store.PRListFilter, status string) string {
	v := url.Values{}
	v.Set("status", status)
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	return "/pulls?" + v.Encode()
}

func ShortRef(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/")
}

func (h *Handlers) page(r *lweb.Request) (layout.Base, error) {
	base, err := layout.Resolve(r, h.store)
	if err != nil {
		return layout.Base{}, err
	}
	workspaces, err := h.store.ListWorkspaces(r)
	if err != nil {
		return layout.Base{}, err
	}
	if len(workspaces) > 0 {
		base.Workspace = workspaces[0]
		for _, ws := range workspaces {
			if ws.Slug == store.DefaultWorkspaceSlug {
				base.Workspace = ws
				break
			}
		}
	}
	base.Section = "pulls"
	return base, nil
}

func (h *Handlers) listPage(r *lweb.Request) (pullListPage, error) {
	base, err := h.page(r)
	if err != nil {
		return pullListPage{}, err
	}
	f, ok := parsePullListFilter(r)
	if !ok {
		return pullListPage{}, store.ErrNotFound
	}
	pulls, total, err := h.store.ListPullRequests(r, f)
	if err != nil {
		return pullListPage{}, err
	}
	perPage := store.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		pulls, total, err = h.store.ListPullRequests(r, f)
		if err != nil {
			return pullListPage{}, err
		}
	}

	page := pullListPage{
		Base:            base,
		Filter:          f,
		Pulls:           pulls,
		Total:           total,
		Page:            f.Page,
		TotalPages:      totalPages,
		Pager:           pager.New(f.Page, totalPages, func(page int) string { return pullListURL(f, page) }),
		HasActiveFilter: f.Query != "" || f.Status != store.PRStatusOpen || f.Sort != "newest",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = (f.Page-1)*perPage + len(pulls)
	}
	return page, nil
}

func (h *Handlers) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("pulls.index", page)
}

func (h *Handlers) formPage(r *lweb.Request, input store.PRInput, heading, action, submitLabel, cancelURL string, pr *store.PullRequest) (pullFormPage, error) {
	base, err := h.page(r)
	if err != nil {
		return pullFormPage{}, err
	}
	refs, err := h.repo.Refs(r)
	if err != nil {
		return pullFormPage{}, err
	}
	current, _ := h.repo.CurrentBranch(r)
	return pullFormPage{
		Base:        base,
		Heading:     heading,
		Action:      action,
		SubmitLabel: submitLabel,
		CancelURL:   cancelURL,
		PR:          pr,
		Refs:        refs,
		Current:     current,
		Input:       input,
	}, nil
}

func (h *Handlers) createPage(r *lweb.Request, input store.PRInput) (pullFormPage, error) {
	lang := i18n.StateFrom(r.Context()).Lang
	return h.formPage(r, input,
		legacyweb.MessageText(lang, "NewPull"),
		"/pulls",
		legacyweb.MessageText(lang, "CreatePull"),
		"/pulls",
		nil,
	)
}

func (h *Handlers) Create(r *lweb.Request) *lweb.Response {
	var input store.PRInput
	refs, err := h.repo.Refs(r)
	if err != nil {
		return lweb.Fail(err)
	}
	for _, want := range []string{"refs/heads/main", "refs/heads/master"} {
		for _, ref := range refs {
			if ref.Name == want {
				input.BaseRef = want
			}
		}
		if input.BaseRef != "" {
			break
		}
	}
	page, err := h.createPage(r, input)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("pulls.form", page)
}

func (h *Handlers) createFormFragment(r *lweb.Request, input store.PRInput) *lweb.Response {
	page, err := h.createPage(r, input)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("pulls.form", page).Fragment("pull-form")
}

func (h *Handlers) createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form pullInput) *lweb.Response {
	input := store.PRInput{BaseRef: form.Base, HeadRef: form.Head, Title: form.Title, Body: form.Body}
	return partial.InvalidForm(r, invalid, pullOldInput(form), func() *lweb.Response {
		return h.createFormFragment(r, input)
	})
}

func (h *Handlers) createRefsInvalid(r *lweb.Request, form pullInput) *lweb.Response {
	invalid := partial.InputError("refs", legacyweb.MessageText(form.lang, "ErrRefsInvalid"))
	if res := h.createFormInvalid(r, invalid, form); res != nil {
		return res
	}
	return lweb.Redirect("/pulls/new").WithErrors(invalid).WithInput()
}

func (h *Handlers) Store(r *lweb.Request) *lweb.Response {
	form := pullInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := h.createFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}

	ctx := r.Context()
	in := store.PRInput{Title: form.Title, Body: form.Body}
	var baseErr, headErr error
	if in.BaseRef, baseErr = h.repo.NormalizeRef(ctx, form.Base); baseErr != nil {
		in.BaseRef = form.Base
	}
	if in.HeadRef, headErr = h.repo.NormalizeRef(ctx, form.Head); headErr != nil {
		in.HeadRef = form.Head
	}
	for _, err := range []error{baseErr, headErr} {
		if err != nil && !errors.Is(err, gitrepo.ErrBadRef) {
			return lweb.Fail(err)
		}
	}
	if baseErr != nil || headErr != nil {
		return h.createRefsInvalid(r, form)
	}

	var err error
	if in.BaseSHA, err = h.repo.RevParse(ctx, in.BaseRef); err != nil {
		return lweb.Fail(err)
	}
	if in.HeadSHA, err = h.repo.RevParse(ctx, in.HeadRef); err != nil {
		return lweb.Fail(err)
	}

	var authorID int64
	if user, err := legacyweb.ResolveSessionUser(r, h.store, r.Request); err == nil && user != nil {
		authorID = user.ID
	} else if err != nil {
		return lweb.Fail(err)
	}
	headSHA := in.HeadSHA
	id, err := h.store.CreatePullRequest(ctx, in, authorID, func(prID int64) error {
		return h.repo.PinHead(ctx, prID, headSHA)
	})
	if err != nil {
		if id == 0 || !errors.Is(err, store.ErrPinFailed) {
			return pullError(err)
		}
		log.Printf("laravelapp: pulls: pin #%d on create: %v", id, err)
	}

	detailURL := fmt.Sprintf("/pulls/%d", id)
	var res *lweb.Response
	if partial.Wants(r) {
		page, pageErr := h.createPage(r, in)
		if pageErr != nil {
			return lweb.Fail(pageErr)
		}
		page.Input = in
		res = lweb.View("pulls.form", struct {
			pullFormPage
			DetailURL string
		}{pullFormPage: page, DetailURL: detailURL}).Fragment("pull-created")
	} else {
		res = lweb.Redirect(detailURL).WithStatus(http.StatusSeeOther)
	}
	return draft.WithCookie(res, form.DraftKey)
}

func (h *Handlers) editPage(r *lweb.Request) (pullFormPage, *store.PullRequest, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return pullFormPage{}, nil, store.ErrNotFound
	}
	pr, err := h.store.GetPullRequest(r, id)
	if err != nil {
		return pullFormPage{}, nil, err
	}
	input := store.PRInput{
		BaseRef:         pr.BaseRef,
		HeadRef:         pr.HeadRef,
		Title:           pr.Title,
		Body:            pr.Body,
		ExpectedVersion: pr.Version,
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/pulls/%d", pr.ID)
	page, err := h.formPage(r, input,
		fmt.Sprintf(legacyweb.MessageText(lang, "EditPull"), pr.ID),
		detailURL+"/edit",
		legacyweb.MessageText(lang, "BtnSavePR"),
		detailURL,
		pr,
	)
	if err != nil {
		return pullFormPage{}, nil, err
	}
	return page, pr, nil
}

func (h *Handlers) Edit(r *lweb.Request) *lweb.Response {
	page, _, err := h.editPage(r)
	if err != nil {
		return pullError(err)
	}
	return lweb.View("pulls.form", page)
}

func (h *Handlers) editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form pullInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, pullOldInput(form), func() *lweb.Response {
		page, _, err := h.editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("pulls.form", page).Fragment("pull-form")
	})
}

func (h *Handlers) Update(r *lweb.Request) *lweb.Response {
	page, pr, err := h.editPage(r)
	if err != nil {
		return pullError(err)
	}
	form := pullInput{lang: i18n.StateFrom(r.Context()).Lang}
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

	input := store.PRInput{
		BaseRef:         pr.BaseRef,
		HeadRef:         pr.HeadRef,
		Title:           form.Title,
		Body:            form.Body,
		ExpectedVersion: form.Version,
	}
	if err := h.store.UpdatePullRequest(r, pr.ID, input); err != nil {
		return pullError(err)
	}

	var res *lweb.Response
	if partial.Wants(r) {
		page.Input = input
		res = lweb.View("pulls.form", struct {
			pullFormPage
			DetailURL string
		}{pullFormPage: page, DetailURL: page.CancelURL}).Fragment("pull-updated")
	} else {
		res = lweb.Redirect(page.CancelURL).WithStatus(http.StatusSeeOther)
	}
	return draft.WithCookie(res, form.DraftKey)
}

func pullError(err error) *lweb.Response {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return lweb.Abort(http.StatusNotFound)
	case errors.Is(err, store.ErrVersionConflict):
		return apperror.Failure(http.StatusConflict, "ErrVersionConflictH", "ErrVersionConflictM", err)
	case errors.Is(err, store.ErrInvalidPRTransition):
		return apperror.Failure(http.StatusConflict, "ErrPRTransitionH", "ErrPRTransitionM", err)
	case errors.Is(err, store.ErrMergeInProgress):
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeInProgress", err)
	case errors.Is(err, store.ErrDuplicatePR):
		return apperror.Failure(http.StatusConflict, "ErrDupPRH", "ErrDupPRM", err)
	case errors.Is(err, store.ErrSameRef):
		return apperror.Failure(http.StatusUnprocessableEntity, "ErrSameRefH", "ErrSameRefM", err)
	default:
		return lweb.Fail(err)
	}
}
