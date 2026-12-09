package viewfuncs

import (
	"context"
	"html/template"
	"time"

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
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/viewdata"
)

func New(ctx context.Context) template.FuncMap {
	lang := func() string { return i18n.StateFrom(ctx).Lang }
	funcs := template.FuncMap{
		"routePath": func(name string, params ...any) (string, error) {
			return routepath.Path(ctx, name, params...)
		},
		"lang":           lang,
		"currentPath":    func() string { return i18n.StateFrom(ctx).CurrentPath },
		"previewURL":     func() string { return i18n.StateFrom(ctx).PreviewURL },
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
		"pullsOn":     func() bool { return services.From(ctx).Pulls != nil },
		"authURL":     authflow.AuthURL,
		"fmtTime":     func(t time.Time) string { return uimessages.FmtTimeFor(lang(), t) },
		"maxTitleLen": func() int { return inputlimits.MaxTitleRunes },
		"issueStatusURL": func(ws *models.Workspace, f issueload.ListFilter, status string) string {
			return issueload.StatusURL(ctx, ws, f, status)
		},
		"issueLabelURL": func(ws *models.Workspace, f issueload.ListFilter, labelID int64) string {
			return issueload.LabelURL(ctx, ws, f, labelID)
		},
		"pullStatusURL": func(f pullload.ListFilter, status string) string { return pullload.StatusURL(ctx, f, status) },
		"shortRef":      pullgit.ShortRef,
		"markdownWS": func(ws *models.Workspace, body string) template.HTML {
			if ws == nil {
				return markdown.RenderForWorkspaceSlug("", body)
			}
			return markdown.RenderForWorkspace(ctx, ws.Slug, body)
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
