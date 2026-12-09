package pulls

import (
	"database/sql"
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

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/draft"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type pullListPage struct {
	layout.Base
	Filter          pullload.ListFilter
	Pulls           []*models.PullRequest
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
	PR          *models.PullRequest
	Refs        []gitrepo.RefName
	Current     string
	Input       actions.PullInput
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
			rule.Required.Message(uimessages.MessageText(f.lang, "TitleRequired")),
			rule.Max(inputlimits.MaxTitleRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "title"), inputlimits.MaxTitleRunes)),
		),
		rule.Field(&f.Body,
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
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

func parsePullListFilter(r *lweb.Request) (pullload.ListFilter, bool) {
	q := r.URL.Query()
	f := pullload.ListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    pager.ParsePage(q.Get("page")),
		PerPage: pager.DefaultListPerPage,
	}
	switch f.Status {
	case "":
		f.Status = models.PullStatusOpen
	case models.PullStatusOpen, models.PullStatusClosed, models.PullStatusMerged, "all":
	default:
		return f, false
	}
	if f.Sort != "oldest" {
		f.Sort = "newest"
	}
	return f, true
}

func pullListURL(f pullload.ListFilter, page int) string {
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

func StatusURL(f pullload.ListFilter, status string) string {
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

func page(r *lweb.Request) (layout.Base, error) {
	base := layout.Resolve(r)
	ws, err := workspace.LookupDefault(r)
	if err != nil {
		return layout.Base{}, err
	}
	base.Workspace = ws
	base.Section = "pulls"
	return base, nil
}

func listPage(r *lweb.Request) (pullListPage, error) {
	base, err := page(r)
	if err != nil {
		return pullListPage{}, err
	}
	f, ok := parsePullListFilter(r)
	if !ok {
		return pullListPage{}, sql.ErrNoRows
	}
	pulls, total, err := pullload.ListPullRequests(r, f)
	if err != nil {
		return pullListPage{}, err
	}
	perPage := pager.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		pulls, total, err = pullload.ListPullRequests(r, f)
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
		HasActiveFilter: f.Query != "" || f.Status != models.PullStatusOpen || f.Sort != "newest",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = (f.Page-1)*perPage + len(pulls)
	}
	return page, nil
}

func Index(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("pulls.index", page)
}

func formPage(r *lweb.Request, input actions.PullInput, heading, action, submitLabel, cancelURL string, pr *models.PullRequest) (pullFormPage, error) {
	repo := services.From(r).Pulls
	base, err := page(r)
	if err != nil {
		return pullFormPage{}, err
	}
	refs, err := repo.Refs(r)
	if err != nil {
		return pullFormPage{}, err
	}
	current, _ := repo.CurrentBranch(r)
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

func createPage(r *lweb.Request, input actions.PullInput) (pullFormPage, error) {
	lang := i18n.StateFrom(r.Context()).Lang
	return formPage(r, input,
		uimessages.MessageText(lang, "NewPull"),
		"/pulls",
		uimessages.MessageText(lang, "CreatePull"),
		"/pulls",
		nil,
	)
}

func Create(r *lweb.Request) *lweb.Response {
	repo := services.From(r).Pulls
	var input actions.PullInput
	refs, err := repo.Refs(r)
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
	page, err := createPage(r, input)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("pulls.form", page)
}

func createFormFragment(r *lweb.Request, input actions.PullInput) *lweb.Response {
	page, err := createPage(r, input)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("pulls.form", page).Fragment("pull-form")
}

func createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form pullInput) *lweb.Response {
	input := actions.PullInput{BaseRef: form.Base, HeadRef: form.Head, Title: form.Title, Body: form.Body}
	return partial.InvalidForm(r, invalid, pullOldInput(form), func() *lweb.Response {
		return createFormFragment(r, input)
	})
}

func createRefsInvalid(r *lweb.Request, form pullInput) *lweb.Response {
	invalid := partial.InputError("refs", uimessages.MessageText(form.lang, "ErrRefsInvalid"))
	if res := createFormInvalid(r, invalid, form); res != nil {
		return res
	}
	return lweb.Redirect("/pulls/new").WithErrors(invalid).WithInput()
}

func Store(r *lweb.Request) *lweb.Response {
	repo := services.From(r).Pulls
	form := pullInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := createFormInvalid(r, partial.ValidationInputError(err), form); res != nil {
			return res
		}
		return lweb.Fail(err)
	}

	ctx := r.Context()
	in := actions.PullInput{Title: form.Title, Body: form.Body}
	var baseErr, headErr error
	if in.BaseRef, baseErr = repo.NormalizeRef(ctx, form.Base); baseErr != nil {
		in.BaseRef = form.Base
	}
	if in.HeadRef, headErr = repo.NormalizeRef(ctx, form.Head); headErr != nil {
		in.HeadRef = form.Head
	}
	for _, err := range []error{baseErr, headErr} {
		if err != nil && !errors.Is(err, gitrepo.ErrBadRef) {
			return lweb.Fail(err)
		}
	}
	if baseErr != nil || headErr != nil {
		return createRefsInvalid(r, form)
	}

	var err error
	if in.BaseSHA, err = repo.RevParse(ctx, in.BaseRef); err != nil {
		return lweb.Fail(err)
	}
	if in.HeadSHA, err = repo.RevParse(ctx, in.HeadRef); err != nil {
		return lweb.Fail(err)
	}

	var authorID int64
	if user := models.CurrentUser(r); user != nil {
		authorID = user.ID
	}
	headSHA := in.HeadSHA
	id, err := actions.CreatePull(ctx, in, authorID, func(prID int64) error {
		return repo.PinHead(ctx, prID, headSHA)
	})
	if err != nil {
		if id == 0 || !errors.Is(err, actions.ErrPinFailed) {
			return pullerror.Error(err)
		}
		log.Printf("laravelapp: pulls: pin #%d on create: %v", id, err)
	}

	detailURL := fmt.Sprintf("/pulls/%d", id)
	var res *lweb.Response
	if partial.Wants(r) {
		page, pageErr := createPage(r, in)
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

func editPage(r *lweb.Request) (pullFormPage, *models.PullRequest, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return pullFormPage{}, nil, sql.ErrNoRows
	}
	pr, err := pullload.PullByID(r, id)
	if err != nil {
		return pullFormPage{}, nil, err
	}
	input := actions.PullInput{
		BaseRef:         pr.BaseRef,
		HeadRef:         pr.HeadRef,
		Title:           pr.Title,
		Body:            pr.Body,
		ExpectedVersion: pr.Version,
	}
	lang := i18n.StateFrom(r.Context()).Lang
	detailURL := fmt.Sprintf("/pulls/%d", pr.ID)
	page, err := formPage(r, input,
		fmt.Sprintf(uimessages.MessageText(lang, "EditPull"), pr.ID),
		detailURL+"/edit",
		uimessages.MessageText(lang, "BtnSavePR"),
		detailURL,
		pr,
	)
	if err != nil {
		return pullFormPage{}, nil, err
	}
	return page, pr, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	page, _, err := editPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.form", page)
}

func editFormInvalid(r *lweb.Request, invalid *lweb.InputError, form pullInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, pullOldInput(form), func() *lweb.Response {
		page, _, err := editPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("pulls.form", page).Fragment("pull-form")
	})
}

func Update(r *lweb.Request) *lweb.Response {
	page, pr, err := editPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	form := pullInput{lang: i18n.StateFrom(r.Context()).Lang}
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

	input := actions.PullInput{
		BaseRef:         pr.BaseRef,
		HeadRef:         pr.HeadRef,
		Title:           form.Title,
		Body:            form.Body,
		ExpectedVersion: form.Version,
	}
	if err := actions.UpdatePull(r, pr.ID, input); err != nil {
		return pullerror.Error(err)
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
