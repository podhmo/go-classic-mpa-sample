// Package shell contains the small browser shell endpoints owned by Laravel.
package shell

import (
	"net/http"
	"net/url"
	"strings"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Home(r *lweb.Request) *lweb.Response {
	ws, err := workspace.LookupDefault(r)
	if err != nil {
		return lweb.Fail(err)
	}
	if ws == nil {
		workspacesURL, err := routepath.Path(r, "workspaces.index")
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.Redirect(workspacesURL).WithStatus(http.StatusFound)
	}
	issuesURL, err := routepath.Path(r, "issues.index", "workspace", ws.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(issuesURL).WithStatus(http.StatusFound)
}

func Locale(r *lweb.Request) *lweb.Response {
	lang := uimessages.NormalizeLang(r.URL.Query().Get("lang"))
	target := "/"
	if ref, err := url.Parse(r.Referer()); err == nil && (ref.Host == "" || ref.Host == r.Host) {
		if t := ref.RequestURI(); strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "//") {
			target = t
		}
	}
	return lweb.Redirect(target).
		WithStatus(http.StatusSeeOther).
		WithCookie(uimessages.LangCookie(lang))
}
