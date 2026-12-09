package workspaces

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// Store is the narrow store surface consumed by the workspace resource.
type Persistence interface {
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error)
	DeleteWorkspace(context.Context, string) error
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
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

func ListFragment(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).ListFragment(r)
}

func Create(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Create(r)
}

func Store(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Store(r)
}

func Delete(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Delete(r)
}

func Destroy(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Destroy(r)
}

func Events(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Events(r)
}

type workspacePage struct {
	layout.Base
	LastWorkspaceError bool
}

type workspaceInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`

	store Persistence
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

func (h *Handlers) page(r *lweb.Request) (workspacePage, error) {
	base, err := layout.Resolve(r, h.store)
	if err != nil {
		return workspacePage{}, err
	}

	return workspacePage{Base: base}, nil
}

func (h *Handlers) listPage(r *lweb.Request) (workspacePage, error) {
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

func (h *Handlers) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page)
}

// ListFragment is the partial-update endpoint for the workspace list. It
// renders the same named block as the full page, so the browser never
// depends on a second, diverging list template.
func (h *Handlers) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page).Fragment("workspace-list")
}

func (h *Handlers) Create(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page.Section = "workspaces"

	return lweb.View("workspaces.create", page)
}

func (h *Handlers) Store(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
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

func (h *Handlers) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspace.Error(err)
	}

	page.Section = "workspaces"
	page.Workspace = ws

	return lweb.View("workspaces.delete", page)
}

func (h *Handlers) Destroy(r *lweb.Request) *lweb.Response {
	slug := r.PathValue("workspace")
	ws, err := h.store.WorkspaceBySlug(r, slug)
	if err != nil {
		return workspace.Error(err)
	}

	if err := h.store.DeleteWorkspace(r, slug); err != nil {
		if errors.Is(err, store.ErrLastWorkspace) {
			page, pageErr := h.page(r)
			if pageErr != nil {
				return lweb.Fail(pageErr)
			}
			page.Workspace = ws
			page.LastWorkspaceError = true

			return lweb.View("workspaces.delete", page).WithStatus(http.StatusUnprocessableEntity)
		}

		return workspace.Error(err)
	}

	return lweb.Redirect("/workspaces").WithStatus(http.StatusSeeOther)
}
