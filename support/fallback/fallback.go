// Package fallback owns the production styled 404 fallback served behind the
// Laravel front controller.
package fallback

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"net/url"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/authflow"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/securityheaders"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

// WithStatic serves exact embedded public asset paths before the browser
// fallback. It keeps the resources package's stdlib asset contract out of the
// Laravel route table while still letting the app fallback compose it.
func WithStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if resources.IsStaticPath(r.URL.Path) {
			h := w.Header()
			securityheaders.Apply(h)
			h.Add("Vary", "Sec-Fetch-Site")
			h.Add("Vary", "Origin")
			h.Add("Vary", "Accept-Language")
			resources.StaticHandler().ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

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
	})
}

// NotFoundHandler returns the narrow production fallback for the outer stdlib
// compatibility path, whose requests do not carry Laravel application services.
// It renders the same Laravel error view as migrated routes without depending
// on the classic internal/web renderer or its frozen store user DTO.
func NotFoundHandler(pullsOn bool) http.Handler {
	return notFoundHandler(func(*http.Request) bool { return pullsOn })
}

func notFoundHandler(pullsOn func(*http.Request) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolution := uimessages.ResolveLocale(r)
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
			"urlquery":    url.QueryEscape,
			// Logout intentionally remains CSRF-exempt while legacy pages exist,
			// so the fallback does not need a token input.
			"csrfField": func() template.HTML { return "" },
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
