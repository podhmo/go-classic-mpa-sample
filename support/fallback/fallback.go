// Package fallback owns the production styled 404 fallback served behind the
// Laravel front controller.
package fallback

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"

	"github.com/podhmo/go-classic-mpa-sample/support/routepath"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/authflow"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/securityheaders"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type page struct {
	layout.Base
	Code    int
	Heading string
	Message string
}

// NotFound returns the production fallback for use inside the Laravel
// application, where request context carries the application services.
func NotFound() http.Handler {
	return notFoundHandler(func(r *http.Request) bool {
		return services.From(r.Context()).Pulls != nil
	}, func(r *http.Request) func(string, ...any) (string, error) {
		return func(name string, params ...any) (string, error) {
			return routepath.Path(r.Context(), name, params...)
		}
	})
}

// NotFoundHandler returns the narrow production fallback for the outer stdlib
// compatibility path, whose requests do not carry Laravel application services.
// It renders the same Laravel error view as migrated routes without depending
// on the classic internal/web renderer or its frozen store user DTO.
func NotFoundHandler(pullsOn bool) http.Handler {
	return notFoundHandler(func(*http.Request) bool { return pullsOn }, func(*http.Request) func(string, ...any) (string, error) {
		return compatibilityRoutePath
	})
}

func notFoundHandler(pullsOn func(*http.Request) bool, routePath func(*http.Request) func(string, ...any) (string, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolution := uimessages.ResolveLocaleForRoute(r, r.URL.Path == "/locale")
		if resolution.RedirectTarget != "" {
			http.SetCookie(w, uimessages.LangCookie(resolution.Lang))
			http.Redirect(w, r, resolution.RedirectTarget, http.StatusSeeOther)
			return
		}

		h := w.Header()
		securityheaders.Apply(h)
		h.Add("Vary", "Sec-Fetch-Site")
		h.Add("Vary", "Origin")
		h.Add("Vary", "Accept-Language")

		lang := resolution.Lang
		funcs := template.FuncMap{
			"lang":        func() string { return lang },
			"jsDict":      func() template.HTMLAttr { return uimessages.JSDictFor(lang) },
			"staticURL":   resources.StaticURL,
			"pullsOn":     func() bool { return pullsOn(r) },
			"currentPath": func() string { return currentPath(r) },
			"previewURL":  func() string { return "" },
			"urlquery":    url.QueryEscape,
			// Logout intentionally remains CSRF-exempt while legacy pages exist,
			// so the fallback does not need a token input.
			"csrfField": func() template.HTML { return "" },
			"routePath": routePath(r),
		}
		uimessages.MessageFuncs(funcs, lang)

		tpl, err := template.New("fallback").Funcs(funcs).ParseFS(resources.Views, "layout.html", "errors/error.html")
		if err != nil {
			log.Printf("fallback: parse error view: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		data := page{
			Base:    layout.Base{User: models.CurrentUser(r.Context())},
			Code:    http.StatusNotFound,
			Heading: uimessages.MessageText(lang, "ErrNotFoundH"),
			Message: uimessages.MessageText(lang, "ErrNotFoundM"),
		}
		var body bytes.Buffer
		if err := tpl.ExecuteTemplate(&body, "layout.html", data); err != nil {
			log.Printf("fallback: render error view: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = body.WriteTo(w)
	})
}

// currentPath mirrors the legacy auth-link behavior closely enough for the
// fallback: GET carries the current URL, while a failed POST returns to the
// submitting page or the issue list rather than to a mutation endpoint.
func currentPath(r *http.Request) string {
	if r.Method == http.MethodPost {
		if r.PostForm != nil {
			if next := r.PostForm.Get("next"); next != "" {
				return authflow.SafeNext(next)
			}
		}
		if ref := r.Referer(); ref != "" {
			if u, err := url.Parse(ref); err == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https") {
				return authflow.SafeNext(u.RequestURI())
			}
		}
		return "/issues"
	}
	return r.URL.RequestURI()
}

// compatibilityRoutePath is the outer stdlib fallback's frozen copy of the
// paths needed by the shared layout. It has no application scope or route
// table, unlike the in-app fallback which asks the router through RoutePath.
func compatibilityRoutePath(name string, params ...any) (string, error) {
	values := map[string]any{}
	for i := 0; i+1 < len(params); i += 2 {
		key, ok := params[i].(string)
		if !ok {
			return "", fmt.Errorf("fallback route parameter %d is not a name", i)
		}
		values[key] = params[i+1]
	}
	query := func(path string) string {
		if len(values) == 0 {
			return path
		}
		q := url.Values{}
		for key, value := range values {
			q.Set(key, fmt.Sprint(value))
		}
		return path + "?" + q.Encode()
	}
	workspace := fmt.Sprint(values["workspace"])
	switch name {
	case "home":
		return "/", nil
	case "issues.index":
		return "/w/" + workspace + "/issues", nil
	case "issues.create":
		return "/w/" + workspace + "/issues/new", nil
	case "discussions.index":
		return "/w/" + workspace + "/discussions", nil
	case "discussions.create":
		return "/w/" + workspace + "/discussions/new", nil
	case "labels.index":
		return "/w/" + workspace + "/labels", nil
	case "pulls.index":
		return "/pulls", nil
	case "workspaces.index":
		return "/workspaces", nil
	case "logout":
		return "/logout", nil
	case "login":
		return query("/login"), nil
	case "register":
		return query("/register"), nil
	case "locale":
		return query("/locale"), nil
	default:
		return "", fmt.Errorf("fallback route %q is not registered", name)
	}
}
