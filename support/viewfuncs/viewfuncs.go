package viewfuncs

import (
	"context"
	"html/template"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/handlers/issues"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pulls"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
)

func New(ctx context.Context, pullsOn bool) template.FuncMap {
	lang := func() string { return i18n.StateFrom(ctx).Lang }
	funcs := template.FuncMap{
		"lang":           lang,
		"currentPath":    func() string { return i18n.StateFrom(ctx).CurrentPath },
		"jsDict":         func() template.HTMLAttr { return legacyweb.JSDictFor(lang()) },
		"staticURL":      resources.StaticURL,
		"modulePreloads": resources.ModulePreloads,
		"labelKind":      func(kind string) string { return legacyweb.LabelKindText(lang(), kind) },
		"labelScope": func(wsID *int64) string {
			if wsID == nil {
				return legacyweb.LabelScopeText(lang(), 0)
			}
			return legacyweb.LabelScopeText(lang(), *wsID)
		},
		"pullsOn":        func() bool { return pullsOn },
		"authURL":        legacyweb.AuthURL,
		"fmtTime":        func(t time.Time) string { return legacyweb.FmtTimeFor(lang(), t) },
		"maxTitleLen":    func() int { return inputlimits.MaxTitleRunes },
		"issueStatusURL": issues.StatusURL,
		"issueLabelURL":  issues.LabelURL,
		"pullStatusURL":  pulls.StatusURL,
		"shortRef":       pulls.ShortRef,
		"markdownWS": func(ws *models.Workspace, body string) template.HTML {
			if ws == nil {
				return legacyweb.RenderMarkdownForWorkspaceSlug("", body)
			}
			return legacyweb.RenderMarkdownForWorkspaceSlug(ws.Slug, body)
		},
		"authorName": func(u any) string {
			switch user := u.(type) {
			case *models.User:
				if user == nil {
					return legacyweb.AuthorNameFor(lang(), nil)
				}
				return legacyweb.AuthorNameFor(lang(), &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt})
			case *store.User:
				return legacyweb.AuthorNameFor(lang(), user)
			default:
				return legacyweb.AuthorNameFor(lang(), nil)
			}
		},
		"hideReasons": func() []string { return moderation.HideReasons },
		"hideReasonLabel": func(code any) string {
			switch reason := code.(type) {
			case string:
				return legacyweb.HideReasonLabelFor(lang(), reason)
			case *string:
				if reason == nil {
					return legacyweb.HideReasonLabelFor(lang(), "")
				}
				return legacyweb.HideReasonLabelFor(lang(), *reason)
			default:
				return legacyweb.HideReasonLabelFor(lang(), "")
			}
		},
		"repliesClause": func(n int) string { return legacyweb.RepliesClauseText(lang(), n) },
		"noun":          func(key string) string { return legacyweb.NounFor(lang(), key) },
		"nounTitle":     func(key string) string { return legacyweb.NounTitleFor(lang(), key) },
		"dict":          viewdata.Dict,
	}
	legacyweb.DynamicMessageFuncs(funcs, lang)

	return funcs
}
