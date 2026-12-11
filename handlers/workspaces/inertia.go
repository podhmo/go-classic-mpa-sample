package workspaces

import (
	"fmt"
	"html/template"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type inertiaWorkspaceListItem struct {
	ID               int64             `json:"id"`
	Slug             string            `json:"slug"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	IssuesCount      int               `json:"issuesCount"`
	DiscussionsCount int               `json:"discussionsCount"`
	URLs             map[string]string `json:"urls"`
}

func inertiaWorkspaceListItemProps(r *lweb.Request, ws *models.Workspace) (inertiaWorkspaceListItem, error) {
	issuesURL, err := routepath.Path(r, "issues.index", "workspace", ws)
	if err != nil {
		return inertiaWorkspaceListItem{}, err
	}
	deleteURL, err := routepath.Path(r, "workspaces.delete", "workspace", ws)
	if err != nil {
		return inertiaWorkspaceListItem{}, err
	}
	return inertiaWorkspaceListItem{
		ID:               ws.ID,
		Slug:             ws.Slug,
		Name:             ws.Name,
		Description:      ws.Description,
		IssuesCount:      ws.IssuesCount,
		DiscussionsCount: ws.DiscussionsCount,
		URLs: map[string]string{
			"issues": issuesURL,
			"delete": deleteURL,
		},
	}, nil
}

func inertiaLang(r *lweb.Request) string {
	return uimessages.ResolveLocaleForRoute(r.Request, false).Lang
}

func IndexInertia(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := inertiaLang(r)
	items := make([]inertiaWorkspaceListItem, 0, len(page.Workspaces))
	for _, ws := range page.Workspaces {
		item, err := inertiaWorkspaceListItemProps(r, ws)
		if err != nil {
			return lweb.Fail(err)
		}
		items = append(items, item)
	}
	createURL, err := routepath.Path(r, "workspaces.create")
	if err != nil {
		return lweb.Fail(err)
	}
	indexURL, err := routepath.Path(r, "workspaces.index")
	if err != nil {
		return lweb.Fail(err)
	}
	eventsURL, err := routepath.Path(r, "workspaces.events")
	if err != nil {
		return lweb.Fail(err)
	}

	props := inertia.Props{
		"workspaces": items,
		"urls": map[string]string{
			"index":  indexURL,
			"create": createURL,
			"events": eventsURL,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"WorkspacesTitle", "NewWorkspace", "WsIssues", "WsDiscussions", "WsEmpty", "BtnDelete",
		),
	}
	if page.Workspace != nil {
		props["workspace"] = inertiaexp.Workspace(r, page.Workspace)
	}

	head.Merge(r, head.Head{Title: uimessages.MessageText(lang, "WorkspacesTitle")})
	return inertia.Render("Workspaces/Index", props)
}

func CreateInertia(r *lweb.Request) *lweb.Response {
	lang := inertiaLang(r)
	action, err := routepath.Path(r, "workspaces.store")
	if err != nil {
		return lweb.Fail(err)
	}
	indexURL, err := routepath.Path(r, "workspaces.index")
	if err != nil {
		return lweb.Fail(err)
	}

	head.Merge(r, head.Head{Title: uimessages.MessageText(lang, "NewWorkspace")})
	return inertia.Render("Workspaces/Create", inertia.Props{
		"input": map[string]string{
			"slug":        inertiaexp.OldInputString(r, "slug"),
			"name":        inertiaexp.OldInputString(r, "name"),
			"description": inertiaexp.OldInputString(r, "description"),
		},
		"urls": map[string]string{
			"action": action,
			"index":  indexURL,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"NewWorkspace", "CreateWorkspace", "FieldSlug", "SlugHint", "FieldName", "NameHint", "FieldDescription", "BtnCancel",
		),
	})
}

func DeleteInertia(r *lweb.Request) *lweb.Response {
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := inertiaLang(r)
	destroyURL, err := routepath.Path(r, "workspaces.destroy", "workspace", ws)
	if err != nil {
		return lweb.Fail(err)
	}
	indexURL, err := routepath.Path(r, "workspaces.index")
	if err != nil {
		return lweb.Fail(err)
	}

	message := uimessages.MessageText(lang, "DeleteWorkspaceDHTML")
	descriptionHTML := fmt.Sprintf(message, template.HTMLEscapeString(ws.Slug), ws.IssuesCount, ws.DiscussionsCount)
	head.Merge(r, head.Head{Title: fmt.Sprintf(uimessages.MessageText(lang, "DeleteWorkspace"), ws.Slug)})
	return inertia.Render("Workspaces/Delete", inertia.Props{
		"workspace": map[string]any{
			"slug":             ws.Slug,
			"issuesCount":      ws.IssuesCount,
			"discussionsCount": ws.DiscussionsCount,
		},
		"deleteDescriptionHTML": descriptionHTML,
		"urls": map[string]string{
			"destroy": destroyURL,
			"index":   indexURL,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"DeleteWorkspaceH", "DeleteLastWorkspace", "BtnCancel", "BtnDeleteWorkspace",
		),
	})
}
