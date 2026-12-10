// Package i18n carries zatudan's legacy locale resolution through the
// Laravel middleware and view-rendering pipeline.
package i18n

import (
	"context"
	"net/http"

	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type contextKey struct{}

type State struct {
	Lang        string
	CurrentPath string
	PreviewURL  string
}

func defaultState() State {
	return State{Lang: "en", CurrentPath: "/"}
}

func StateFrom(ctx context.Context) State {
	if state, ok := ctx.Value(contextKey{}).(State); ok {
		return state
	}

	return defaultState()
}

// Localize applies the legacy locale resolution rules to routes owned by
// Laravel and makes the result visible to handlers and view functions.
func Localize(r *lweb.Request, next lweb.Next) *lweb.Response {
	resolution := uimessages.ResolveLocaleForRoute(r.Request, r.RouteIs("locale"))
	if resolution.RedirectTarget != "" {
		return lweb.Redirect(resolution.RedirectTarget).
			WithStatus(http.StatusSeeOther).
			WithCookie(uimessages.LangCookie(resolution.Lang))
	}

	previewURL := routepath.MustPath(r, "preview.store")
	if workspaceSlug := r.PathValue("workspace"); workspaceSlug != "" {
		previewURL = routepath.MustPath(r, "preview.workspace.store", "workspace", workspaceSlug)
	}
	state := State{Lang: resolution.Lang, CurrentPath: r.URL.RequestURI(), PreviewURL: previewURL}
	return next(r.WithContext(context.WithValue(r.Context(), contextKey{}, state)))
}

func Localized(route *routing.Route) *routing.Route {
	return route.Middleware(lweb.MiddlewareFunc(Localize))
}
