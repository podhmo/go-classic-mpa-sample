// Package inertiaexp wires the experimental CSR-only Inertia prototype.
package inertiaexp

import (
	"fmt"
	"os"
	"time"

	"go.laravel.com/inertia"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

// Enabled selects the experimental React/Inertia issue frontend. The prototype
// is deliberately startup-scoped: classic SSR remains the default comparison
// baseline, while ZATUDAN_FRONTEND=inertia replaces only the migrated routes.
func Enabled() bool {
	return os.Getenv("ZATUDAN_FRONTEND") == "inertia"
}

type WorkspaceProps struct {
	ID   int64             `json:"id"`
	Slug string            `json:"slug"`
	Name string            `json:"name"`
	URLs map[string]string `json:"urls"`
}

func Workspace(r *lweb.Request, ws *models.Workspace) WorkspaceProps {
	return WorkspaceProps{
		ID:   ws.ID,
		Slug: ws.Slug,
		Name: ws.Name,
		URLs: map[string]string{
			"issues":      routepath.MustPath(r, "issues.index", "workspace", ws),
			"issueCreate": routepath.MustPath(r, "issues.create", "workspace", ws),
			"discussions": routepath.MustPath(r, "discussions.index", "workspace", ws),
			"labels":      routepath.MustPath(r, "labels.index", "workspace", ws),
		},
	}
}

func OldInputString(r *lweb.Request, key string) string {
	value, ok := r.Session().OldInput(key)
	if !ok || value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func Middleware() inertia.Middleware {
	return inertia.Middleware{
		Share:     Share,
		ErrorPage: "Error",
	}
}

// IsVisit reports an Inertia client visit. Mutation handlers can use it to
// adapt browser error affordances while keeping the classic endpoint contract
// for non-Inertia callers.
func IsVisit(r *lweb.Request) bool {
	return r.Header.Get("X-Inertia") != ""
}

// FlashNotice flashes a success toast and a unique identity for it. React uses
// the identity because consecutive redirects may otherwise carry the same
// localized notice string without changing the props value.
func FlashNotice(res *lweb.Response, message string) *lweb.Response {
	return res.With("notice", message).With("notice_id", time.Now().UnixNano())
}

func MessageMap(lang string, names ...string) map[string]string {
	messages := make(map[string]string, len(names))
	for _, name := range names {
		messages[name] = uimessages.MessageText(lang, name)
	}
	return messages
}

func Share(r *lweb.Request) (inertia.Props, error) {
	lang := uimessages.ResolveLocaleForRoute(r.Request, false).Lang
	paths := map[string]string{}
	for name, routeName := range map[string]string{
		"home":       "home",
		"workspaces": "workspaces.index",
		"login":      "login",
		"register":   "register",
		"logout":     "logout",
		"locale":     "locale",
	} {
		path, err := routepath.Path(r, routeName)
		if err != nil {
			return nil, err
		}
		paths[name] = path
	}

	var user any
	if current := models.CurrentUser(r); current != nil {
		user = map[string]any{"id": current.ID, "name": current.Name}
	}

	csrfToken := ""
	if r.HasSession() {
		csrfToken = r.Session().Token()
	}

	var status any
	if value, ok := r.Session().Get("status").(string); ok && value != "" {
		status = value
	}
	var notice any
	if value, ok := r.Session().Get("notice").(string); ok && value != "" {
		notice = value
	}
	var noticeID any
	if value := r.Session().Get("notice_id"); value != nil {
		noticeID = fmt.Sprint(value)
	}

	return inertia.Props{
		"locale":    lang,
		"auth":      map[string]any{"user": user},
		"appUrls":   paths,
		"csrfToken": csrfToken,
		"status":    status,
		"notice":    notice,
		"noticeId":  noticeID,
		"messages": MessageMap(lang,
			"AppName",
			"LayoutSkip",
			"LayoutNavMain",
			"LayoutNavIssues",
			"LayoutNavDiscussions",
			"LayoutNavLabels",
			"LayoutNavPulls",
			"LayoutNavWorkspaces",
			"LayoutNavNewIssue",
			"LayoutNavLogout",
			"LayoutNavLogin",
			"LayoutNavRegister",
			"LayoutFooter",
			"JSWrite",
			"JSPreview",
			"JSPreviewEmpty",
			"JSWriteFor",
			"JSPreviewFor",
			"JSUpdated",
			"JSToastNotifications",
			"JSToastClose",
		),
	}, nil
}
