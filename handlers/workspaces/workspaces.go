package workspaces

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"
)

const workspaceSlugPattern = `^[a-z0-9][a-z0-9_-]{0,62}$`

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
			rule.Required.Message(uimessages.MessageText(f.lang, "SlugRequired")),
			rule.Regex(workspaceSlugPattern).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrSlugPattern"), workspaceSlugPattern)),
			model.Unique[models.Workspace]().Message(uimessages.MessageText(f.lang, "ErrSlugTaken")),
		),
		rule.Field(&f.Name,
			rule.Max(inputlimits.MaxTitleRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "name"), inputlimits.MaxTitleRunes)),
		),
		rule.Field(&f.Description,
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "description"), inputlimits.MaxBodyRunes)),
		),
	)
}

func page(r *lweb.Request) (workspacePage, error) {
	base := layout.Resolve(r)

	return workspacePage{Base: base}, nil
}

func listPage(r *lweb.Request) (workspacePage, error) {
	page, err := page(r)
	if err != nil {
		return workspacePage{}, err
	}
	workspaces, err := workspace.List(r)
	if err != nil {
		return workspacePage{}, err
	}

	var nav *models.Workspace
	for _, ws := range workspaces {
		if ws.Slug == models.DefaultWorkspaceSlug {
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

	in := actions.WorkspaceInput{Slug: form.Slug, Name: form.Name, Description: form.Description}
	if _, err := actions.CreateWorkspace(r, in); err != nil {
		if errors.Is(err, actions.ErrDuplicateSlug) {
			return lweb.Invalid("slug", uimessages.MessageText(lang, "ErrSlugTaken"))
		}

		return lweb.Fail(err)
	}

	issuesURL, err := routepath.Path(r, "issues.index", "workspace", in.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(issuesURL).WithStatus(http.StatusSeeOther)
}

func Delete(r *lweb.Request) *lweb.Response {
	page, err := page(r)
	if err != nil {
		return lweb.Fail(err)
	}
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return workspace.Error(err)
	}

	page.Section = "workspaces"
	page.Workspace = ws

	return lweb.View("workspaces.delete", page)
}

func Destroy(r *lweb.Request) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return workspace.Error(err)
	}

	if err := actions.DeleteWorkspace(r, ws.Slug); err != nil {
		if errors.Is(err, actions.ErrLastWorkspace) {
			if inertiaexp.IsVisit(r) {
				deleteURL, pathErr := routepath.Path(r, "workspaces.delete", "workspace", ws)
				if pathErr != nil {
					return lweb.Fail(pathErr)
				}
				return lweb.Redirect(deleteURL).
					WithError("workspace", uimessages.MessageText(lang, "DeleteLastWorkspace")).
					WithStatus(http.StatusSeeOther)
			}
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

	workspacesURL, err := routepath.Path(r, "workspaces.index")
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(workspacesURL).WithStatus(http.StatusSeeOther)
}
