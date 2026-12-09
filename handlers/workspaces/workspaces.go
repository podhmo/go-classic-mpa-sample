package workspaces

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

type workspacePage struct {
	layout.Base
	LastWorkspaceError bool
}

type workspaceInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`

	lang string
}

func (f *workspaceInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Slug,
			rule.Required.Message(legacyweb.MessageText(f.lang, "SlugRequired")),
			rule.Regex(store.WorkspaceSlugPattern()).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrSlugPattern"), store.WorkspaceSlugPattern())),
			model.Unique[models.Workspace]().Message(legacyweb.MessageText(f.lang, "ErrSlugTaken")),
		),
		rule.Field(&f.Name,
			rule.Max(store.MaxTitleRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "name"), store.MaxTitleRunes)),
		),
		rule.Field(&f.Description,
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "description"), store.MaxBodyRunes)),
		),
	)
}

func page(r *lweb.Request) (workspacePage, error) {
	base := layout.Resolve(r)

	return workspacePage{Base: base}, nil
}

func legacyWorkspace(ws models.Workspace) *store.Workspace {
	return &store.Workspace{
		ID:              ws.ID,
		Slug:            ws.Slug,
		Name:            ws.Name,
		Description:     ws.Description,
		CreatedAt:       ws.CreatedAt,
		IssueCount:      ws.IssuesCount,
		DiscussionCount: ws.DiscussionsCount,
	}
}

func workspaceBySlug(r *lweb.Request, slug string) (*store.Workspace, error) {
	ws, err := model.Query[models.Workspace]().WithCount("issues", "discussions").Where("slug", "=", slug).First(r)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return legacyWorkspace(ws), nil
}

func workspaceList(r *lweb.Request) ([]*store.Workspace, error) {
	workspaces, err := model.Query[models.Workspace]().WithCount("issues", "discussions").OrderBy("slug").Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]*store.Workspace, 0, len(workspaces))
	for _, ws := range workspaces {
		out = append(out, legacyWorkspace(ws))
	}
	return out, nil
}

func listPage(r *lweb.Request) (workspacePage, error) {
	page, err := page(r)
	if err != nil {
		return workspacePage{}, err
	}
	workspaces, err := workspaceList(r)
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

func Index(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page)
}

// ListFragment is the partial-update endpoint for the workspace list. It
// renders the same named block as the full page, so the browser never
// depends on a second, diverging list template.
func ListFragment(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.View("workspaces.index", page).Fragment("workspace-list")
}

func Create(r *lweb.Request) *lweb.Response {
	page, err := page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page.Section = "workspaces"

	return lweb.View("workspaces.create", page)
}

func Store(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	form := workspaceInput{lang: lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}

	in := store.WorkspaceInput{Slug: form.Slug, Name: form.Name, Description: form.Description}
	if _, err := actions.CreateWorkspace(r, in); err != nil {
		if errors.Is(err, store.ErrDuplicateSlug) {
			return lweb.Invalid("slug", legacyweb.MessageText(lang, "ErrSlugTaken"))
		}

		return lweb.Fail(err)
	}

	return lweb.Redirect("/w/" + in.Slug + "/issues").WithStatus(http.StatusSeeOther)
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	ws, err := workspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspace.Error(err)
	}

	page.Section = "workspaces"
	page.Workspace = ws

	return lweb.View("workspaces.delete", page)
}

func Destroy(r *lweb.Request) *lweb.Response {
	slug := r.PathValue("workspace")
	ws, err := workspaceBySlug(r, slug)
	if err != nil {
		return workspace.Error(err)
	}

	if err := actions.DeleteWorkspace(r, slug); err != nil {
		if errors.Is(err, store.ErrLastWorkspace) {
			page, pageErr := page(r)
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
