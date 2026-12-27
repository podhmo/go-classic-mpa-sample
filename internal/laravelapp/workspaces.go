package laravelapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// workspaceStore is the narrow store surface consumed by the Laravel
// workspace slice. Keeping this an interface lets the storybook render the
// same routes against fixture data without opening SQLite.
type workspaceStore interface {
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error)
	DeleteWorkspace(context.Context, string) error
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
}

// Workspaces is the first vertical slice migrated from internal/web to
// Laravel Go. It intentionally reuses the existing store while schema/model
// migration is still undecided (docs/sketch/ja/laravel-go.md).
type Workspaces struct {
	store workspaceStore
	hub   *events.Hub
}

type workspacePage struct {
	Section            string
	Workspace          *store.Workspace
	Workspaces         []*store.Workspace
	User               *store.User
	LastWorkspaceError bool
}

type workspaceInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`

	store workspaceStore
	lang  string
}

func (f *workspaceInput) Rules() validation.Rules {
	uniqueSlug := rule.Func(func(ctx context.Context, field validation.Field) error {
		_, err := f.store.WorkspaceRefBySlug(ctx, field.String())
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		return field.Fail(legacyweb.MessageText(f.lang, "ErrSlugTaken"))
	})

	return validation.For(f,
		rule.Field(&f.Slug,
			rule.Required.Message(legacyweb.MessageText(f.lang, "SlugRequired")),
			rule.Regex(store.WorkspaceSlugPattern()).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrSlugPattern"), store.WorkspaceSlugPattern())),
			uniqueSlug,
		),
		rule.Field(&f.Name,
			rule.Max(store.MaxTitleRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "name"), store.MaxTitleRunes)),
		),
		rule.Field(&f.Description,
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "description"), store.MaxBodyRunes)),
		),
	)
}

func (h *Workspaces) page(r *lweb.Request) (workspacePage, error) {
	user, err := legacyweb.ResolveSessionUser(r, h.store, r.Request)
	if err != nil {
		return workspacePage{}, err
	}

	return workspacePage{User: user}, nil
}

func (h *Workspaces) listPage(r *lweb.Request) (workspacePage, error) {
	page, err := h.page(r)
	if err != nil {
		return workspacePage{}, err
	}
	workspaces, err := h.store.ListWorkspaces(r)
	if err != nil {
		return workspacePage{}, err
	}

	var nav *store.Workspace
	for _, ws := range workspaces {
		if ws.Slug == store.DefaultWorkspaceSlug {
			nav = ws
		}
	}
	if nav == nil && len(workspaces) > 0 {
		nav = workspaces[0]
	}

	page.Section = "workspaces"
	page.Workspace = nav
	page.Workspaces = workspaces
	return page, nil
}

func (h *Workspaces) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page)
}

// ListFragment is the partial-update endpoint for the workspace list. It
// renders the same named block as the full page, so the browser never
// depends on a second, diverging list template.
func (h *Workspaces) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page).Fragment("workspace-list")
}

func (h *Workspaces) Create(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page.Section = "workspaces"

	return lweb.View("workspaces.create", page)
}

func (h *Workspaces) Store(r *lweb.Request) *lweb.Response {
	lang := localeStateFrom(r.Context()).Lang
	form := workspaceInput{store: h.store, lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}

	in := store.WorkspaceInput{Slug: form.Slug, Name: form.Name, Description: form.Description}
	if _, err := h.store.CreateWorkspace(r, in); err != nil {
		if errors.Is(err, store.ErrDuplicateSlug) {
			return lweb.Invalid("slug", legacyweb.MessageText(lang, "ErrSlugTaken"))
		}

		return lweb.Fail(err)
	}

	return lweb.Redirect("/w/" + in.Slug + "/issues").WithStatus(http.StatusSeeOther)
}

func (h *Workspaces) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	workspace, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspaceError(err)
	}

	page.Section = "workspaces"
	page.Workspace = workspace

	return lweb.View("workspaces.delete", page)
}

func (h *Workspaces) Destroy(r *lweb.Request) *lweb.Response {
	slug := r.PathValue("workspace")
	workspace, err := h.store.WorkspaceBySlug(r, slug)
	if err != nil {
		return workspaceError(err)
	}

	if err := h.store.DeleteWorkspace(r, slug); err != nil {
		if errors.Is(err, store.ErrLastWorkspace) {
			page, pageErr := h.page(r)
			if pageErr != nil {
				return lweb.Fail(pageErr)
			}
			page.Workspace = workspace
			page.LastWorkspaceError = true

			return lweb.View("workspaces.delete", page).WithStatus(http.StatusUnprocessableEntity)
		}

		return workspaceError(err)
	}

	return lweb.Redirect("/workspaces").WithStatus(http.StatusSeeOther)
}

func rebaseLaravelWorkspacePath(r *lweb.Request, prefix string) string {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	target := prefix
	if len(parts) > 2 {
		target += "/" + parts[2]
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return target
}

type canonicalWorkspaceRedirect struct {
	target string
}

func (e *canonicalWorkspaceRedirect) Error() string {
	return "canonical workspace redirect"
}

func workspaceError(err error) *lweb.Response {
	var redirect *canonicalWorkspaceRedirect
	if errors.As(err, &redirect) {
		return lweb.Redirect(redirect.target).WithStatus(http.StatusFound)
	}
	if errors.Is(err, store.ErrNotFound) {
		return lweb.Abort(http.StatusNotFound)
	}

	return lweb.Fail(err)
}
