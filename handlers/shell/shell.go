// Package shell contains the small browser shell endpoints owned by Laravel.
package shell

import (
	"net/http"
	"net/url"
	"strings"

	lweb "go.laravel.com/web"

	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Home(r *lweb.Request) *lweb.Response {
	ws, err := workspace.LookupDefault(r.Context(), services.From(r).Store)
	if err != nil {
		return lweb.Fail(err)
	}
	if ws == nil {
		return lweb.Redirect("/workspaces").WithStatus(http.StatusFound)
	}
	return lweb.Redirect("/w/" + ws.Slug + "/issues").WithStatus(http.StatusFound)
}

func Locale(r *lweb.Request) *lweb.Response {
	lang := legacyweb.NormalizeLang(r.URL.Query().Get("lang"))
	target := "/"
	if ref, err := url.Parse(r.Referer()); err == nil && (ref.Host == "" || ref.Host == r.Host) {
		if t := ref.RequestURI(); strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "//") {
			target = t
		}
	}
	return lweb.Redirect(target).
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.LangCookie(lang))
}
