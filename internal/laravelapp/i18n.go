package laravelapp

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

type localeContextKey struct{}

type localeState struct {
	Lang        string
	CurrentPath string
}

func defaultLocaleState() localeState {
	return localeState{Lang: "en", CurrentPath: "/"}
}

func localeStateFrom(ctx context.Context) localeState {
	if state, ok := ctx.Value(localeContextKey{}).(localeState); ok {
		return state
	}

	return defaultLocaleState()
}

// localize applies the legacy locale resolution rules to routes owned by
// Laravel. /locale itself remains a legacy fallback route; this middleware
// only needs to make the same cookie/Accept-Language choice visible to views.
func localize(r *lweb.Request, next lweb.Next) *lweb.Response {
	resolution := legacyweb.ResolveLocale(r.Request)
	if resolution.RedirectTarget != "" {
		return lweb.Redirect(resolution.RedirectTarget).
			WithStatus(http.StatusSeeOther).
			WithCookie(legacyweb.LangCookie(resolution.Lang))
	}

	state := localeState{Lang: resolution.Lang, CurrentPath: r.URL.RequestURI()}
	return next(r.WithContext(context.WithValue(r.Context(), localeContextKey{}, state)))
}

func localized(route *routing.Route) *routing.Route {
	return route.Middleware(lweb.MiddlewareFunc(localize))
}

func viewFuncs(ctx context.Context, pullsOn bool) template.FuncMap {
	lang := func() string { return localeStateFrom(ctx).Lang }
	funcs := template.FuncMap{
		"lang":           lang,
		"currentPath":    func() string { return localeStateFrom(ctx).CurrentPath },
		"jsDict":         func() template.HTMLAttr { return legacyweb.JSDictFor(lang()) },
		"staticURL":      legacyweb.StaticURL,
		"modulePreloads": legacyweb.ModulePreloads,
		"labelKind":      func(kind string) string { return legacyweb.LabelKindText(lang(), kind) },
		"labelScope":     func(wsID int64) string { return legacyweb.LabelScopeText(lang(), wsID) },
		"pullsOn":        func() bool { return pullsOn },
		"authURL":        legacyweb.AuthURL,
		"fmtTime":        func(t time.Time) string { return legacyweb.FmtTimeFor(lang(), t) },
		"maxTitleLen":    func() int { return store.MaxTitleRunes },
		"issueStatusURL": issueStatusURL,
		"issueLabelURL":  issueLabelURL,
		"pullStatusURL":  pullStatusURL,
		"shortRef":       shortPullRef,
		"markdownWS":     legacyweb.RenderMarkdownForWorkspace,
		"authorName":     func(u *store.User) string { return legacyweb.AuthorNameFor(lang(), u) },
		"authorHTML":     func(u *store.User) template.HTML { return legacyweb.AuthorHTMLFor(lang(), u) },
		"hideReasons":    func() []string { return store.HideReasons },
		"hideReasonLabel": func(code string) string {
			return legacyweb.HideReasonLabelFor(lang(), code)
		},
		"repliesClause":    func(n int) string { return legacyweb.RepliesClauseText(lang(), n) },
		"threadIndexTitle": legacyweb.ThreadIndexTitle,
		"threadCount":      func(n int) string { return legacyweb.ThreadCountText(lang(), n) },
		"replyCount":       func(n int) string { return legacyweb.ReplyCountText(lang(), n) },
		"noun":             func(key string) string { return legacyweb.NounFor(lang(), key) },
		"nounTitle":        func(key string) string { return legacyweb.NounTitleFor(lang(), key) },
		"dict":             templateDict,
	}
	legacyweb.DynamicMessageFuncs(funcs, lang)

	return funcs
}

func templateDict(pairs ...any) map[string]any {
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, _ := pairs[i].(string)
		m[key] = pairs[i+1]
	}
	return m
}
