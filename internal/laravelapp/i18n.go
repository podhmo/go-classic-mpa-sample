package laravelapp

import (
	"context"
	"html/template"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
)

func ViewFuncs(ctx context.Context, pullsOn bool) template.FuncMap {
	lang := func() string { return i18n.StateFrom(ctx).Lang }
	funcs := template.FuncMap{
		"lang":           lang,
		"currentPath":    func() string { return i18n.StateFrom(ctx).CurrentPath },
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
		"hideReasons":    func() []string { return store.HideReasons },
		"hideReasonLabel": func(code string) string {
			return legacyweb.HideReasonLabelFor(lang(), code)
		},
		"repliesClause": func(n int) string { return legacyweb.RepliesClauseText(lang(), n) },
		"noun":          func(key string) string { return legacyweb.NounFor(lang(), key) },
		"nounTitle":     func(key string) string { return legacyweb.NounTitleFor(lang(), key) },
		"dict":          templateDict,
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
