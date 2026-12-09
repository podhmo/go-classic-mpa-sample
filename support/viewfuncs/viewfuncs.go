package viewfuncs

import (
	"context"
	"html/template"
	neturl "net/url"
	"time"

	"go.laravel.com/urls"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/authflow"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/markdown"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
)

// RoutePath generates a named route through the application router and keeps
// only the browser-relative path/query/fragment used by zatudan's classic SSR
// wire. It deliberately does not expose Laravel's absolute host in HTML.
func RoutePath(ctx context.Context, name string, params ...any) (string, error) {
	generated, err := urls.Route(ctx, name, params...)
	if err != nil {
		return "", err
	}
	parsed, err := neturl.Parse(generated)
	if err != nil {
		return "", err
	}
	path := parsed.EscapedPath()
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	return path, nil
}

func New(ctx context.Context) template.FuncMap {
	lang := func() string { return i18n.StateFrom(ctx).Lang }
	funcs := template.FuncMap{
		"routePath": func(name string, params ...any) (string, error) {
			return RoutePath(ctx, name, params...)
		},
		"lang":           lang,
		"currentPath":    func() string { return i18n.StateFrom(ctx).CurrentPath },
		"jsDict":         func() template.HTMLAttr { return uimessages.JSDictFor(lang()) },
		"staticURL":      resources.StaticURL,
		"modulePreloads": resources.ModulePreloads,
		"labelKind":      func(kind string) string { return uimessages.LabelKindText(lang(), kind) },
		"labelScope": func(wsID *int64) string {
			if wsID == nil {
				return uimessages.LabelScopeText(lang(), 0)
			}
			return uimessages.LabelScopeText(lang(), *wsID)
		},
		"pullsOn":        func() bool { return services.From(ctx).Pulls != nil },
		"authURL":        authflow.AuthURL,
		"fmtTime":        func(t time.Time) string { return uimessages.FmtTimeFor(lang(), t) },
		"maxTitleLen":    func() int { return inputlimits.MaxTitleRunes },
		"issueStatusURL": issueload.StatusURL,
		"issueLabelURL":  issueload.LabelURL,
		"pullStatusURL":  pullload.StatusURL,
		"shortRef":       pullgit.ShortRef,
		"markdownWS": func(ws *models.Workspace, body string) template.HTML {
			if ws == nil {
				return markdown.RenderForWorkspaceSlug("", body)
			}
			return markdown.RenderForWorkspaceSlug(ws.Slug, body)
		},
		"authorName": func(u any) string {
			if user, ok := u.(*models.User); ok && user != nil {
				return user.Name
			}
			return uimessages.AnonymousName(lang())
		},
		"hideReasons": func() []string { return moderation.HideReasons },
		"hideReasonLabel": func(code any) string {
			switch reason := code.(type) {
			case string:
				return uimessages.HideReasonLabelFor(lang(), reason)
			case *string:
				if reason == nil {
					return uimessages.HideReasonLabelFor(lang(), "")
				}
				return uimessages.HideReasonLabelFor(lang(), *reason)
			default:
				return uimessages.HideReasonLabelFor(lang(), "")
			}
		},
		"repliesClause": func(n int) string { return uimessages.RepliesClauseText(lang(), n) },
		"noun":          func(key string) string { return uimessages.NounFor(lang(), key) },
		"nounTitle":     func(key string) string { return uimessages.NounTitleFor(lang(), key) },
		"dict":          viewdata.Dict,
	}
	uimessages.DynamicMessageFuncs(funcs, lang)

	return funcs
}
