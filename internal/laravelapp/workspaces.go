package laravelapp

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// Workspaces is the first vertical slice migrated from internal/web to
// Laravel Go. It intentionally reuses the existing store while schema/model
// migration is still undecided (docs/sketch/ja/laravel-go.md).
type Workspaces struct {
	store *store.Store
}

type workspacePage struct {
	Workspace  *store.Workspace
	Workspaces []*store.Workspace
	User       *store.User
	Error      string
}

type workspaceInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`

	store *store.Store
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

		return field.Fail("The slug has already been taken.")
	})

	return validation.For(f,
		rule.Field(&f.Slug, rule.Required, rule.Regex(store.WorkspaceSlugPattern()), uniqueSlug),
		rule.Field(&f.Name, rule.Max(store.MaxTitleRunes)),
		rule.Field(&f.Description, rule.Max(store.MaxBodyRunes)),
	)
}

func (h *Workspaces) page(r *lweb.Request) (workspacePage, error) {
	user, err := legacyweb.ResolveSessionUser(r, h.store, r.Request)
	if err != nil {
		return workspacePage{}, err
	}

	return workspacePage{User: user}, nil
}

func (h *Workspaces) Index(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	workspaces, err := h.store.ListWorkspaces(r)
	if err != nil {
		return lweb.Fail(err)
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

	page.Workspace = nav
	page.Workspaces = workspaces

	return lweb.View("workspaces.index", page)
}

func (h *Workspaces) Create(r *lweb.Request) *lweb.Response {
	page, err := h.page(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.create", page)
}

func (h *Workspaces) Store(r *lweb.Request) *lweb.Response {
	form := workspaceInput{store: h.store}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}

	in := store.WorkspaceInput{Slug: form.Slug, Name: form.Name, Description: form.Description}
	if _, err := h.store.CreateWorkspace(r, in); err != nil {
		if errors.Is(err, store.ErrDuplicateSlug) {
			return lweb.Invalid("slug", "The slug has already been taken.")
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
			page.Error = "The last remaining workspace cannot be deleted."

			return lweb.View("workspaces.delete", page).WithStatus(http.StatusUnprocessableEntity)
		}

		return workspaceError(err)
	}

	return lweb.Redirect("/workspaces").WithStatus(http.StatusSeeOther)
}

func workspaceError(err error) *lweb.Response {
	if errors.Is(err, store.ErrNotFound) {
		return lweb.Abort(http.StatusNotFound)
	}

	return lweb.Fail(err)
}
