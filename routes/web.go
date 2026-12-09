// Package routes registers the browser routes owned by the Laravel front controller.
package routes

import (
	"net/http"

	laravelauth "go.laravel.com/auth"
	"go.laravel.com/config"
	lmiddleware "go.laravel.com/middleware"
	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/handlers/auth"
	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionanswers"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionposts"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionreplies"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionreplyhides"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussions"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionthreadhides"
	"github.com/podhmo/go-classic-mpa-sample/handlers/discussionthreads"
	"github.com/podhmo/go-classic-mpa-sample/handlers/issuecommenthides"
	"github.com/podhmo/go-classic-mpa-sample/handlers/issuecomments"
	"github.com/podhmo/go-classic-mpa-sample/handlers/issues"
	"github.com/podhmo/go-classic-mpa-sample/handlers/issuestatus"
	"github.com/podhmo/go-classic-mpa-sample/handlers/labelarchives"
	"github.com/podhmo/go-classic-mpa-sample/handlers/labels"
	"github.com/podhmo/go-classic-mpa-sample/handlers/preview"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullcommenthides"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullcomments"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullfiles"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullmerges"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullpinrepairs"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pulls"
	"github.com/podhmo/go-classic-mpa-sample/handlers/pullstatus"
	"github.com/podhmo/go-classic-mpa-sample/handlers/shell"
	"github.com/podhmo/go-classic-mpa-sample/handlers/workspaces"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/support/crossorigin"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/pullfeature"
)

// Web registers the production web route table.
func Web(route *routing.Router, cfg *config.Config) {
	WebWithFallback(fallback.WithStatic(fallback.NotFound()))(route, cfg)
}

// WebWithFallback returns web route registration for comparison tests that
// still substitute the classic fallback. Production uses Web.
func WebWithFallback(legacy http.Handler) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		withoutAuth := []lweb.Middleware{laravelauth.Session[models.User]{}}
		stateless := func(middleware ...lweb.Middleware) []lweb.Middleware {
			return append(middleware, withoutAuth...)
		}

		i18n.Localized(route.Get("/", shell.Home)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Name("home")
		i18n.Localized(route.Get("/locale", shell.Locale)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Name("locale")
		i18n.Localized(route.Get("/login", auth.LoginForm)).Name("login")
		i18n.Localized(route.Post("/login", auth.Login)).Name("login.store")
		i18n.Localized(route.Get("/register", auth.RegisterForm)).Name("register")
		i18n.Localized(route.Post("/register", auth.Register)).Name("register.store")
		// Until every legacy layout carries a Laravel CSRF token, keep the
		// legacy logout contract: POST only plus the stdlib cross-origin
		// check, not Laravel session CSRF. Otherwise unmigrated pages can
		// submit a tokenless same-origin form and receive 403 without
		// deleting the legacy session.
		i18n.Localized(route.Post("/logout", auth.Logout).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(lmiddleware.ValidateCSRFToken{})).Name("logout")
		i18n.Localized(route.Post("/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Limits(lweb.Limits{Body: inputlimits.MaxFormBytes})).Name("preview.store")
		i18n.Localized(route.Post("/w/{workspace}/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Limits(lweb.Limits{Body: inputlimits.MaxFormBytes})).Name("preview.workspace.store")
		i18n.Localized(route.Get("/workspaces", workspaces.Index)).Name("workspaces.index")
		i18n.Localized(route.Get("/workspaces/new", workspaces.Create)).Name("workspaces.create")
		i18n.Localized(route.Post("/workspaces", workspaces.Store)).Name("workspaces.store")
		i18n.Localized(route.Get("/workspaces/fragments/list", workspaces.ListFragment)).Name("workspaces.fragments.list")
		i18n.Localized(route.Get("/workspaces/events", workspaces.Events)).Name("workspaces.events")
		i18n.Localized(route.Get("/w/{workspace}/delete", workspaces.Delete)).Name("workspaces.delete")
		i18n.Localized(route.Post("/w/{workspace}/delete", workspaces.Destroy)).Name("workspaces.destroy")
		i18n.Localized(route.Get("/w/{workspace}/issues", issues.Index)).Name("issues.index")
		i18n.Localized(route.Get("/w/{workspace}/issues/new", issues.Create)).Name("issues.create")
		i18n.Localized(route.Post("/w/{workspace}/issues", issues.Store)).Name("issues.store")
		i18n.Localized(route.Get("/w/{workspace}/issues/fragments/list", issues.ListFragment)).Name("issues.fragments.list")
		i18n.Localized(route.Get("/w/{workspace}/issues/events", issues.Events)).Name("issues.events")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}", issues.Show)).Name("issues.show")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/markdown", issues.Markdown)).Name("issues.markdown")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/events", issues.DetailEvents)).Name("issues.events.detail")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/fragments/article", issues.ArticleFragment)).Name("issues.fragments.article")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/fragments/comments", issues.CommentsFragment)).Name("issues.fragments.comments")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/status", issuestatus.Store)).Name("issues.status.update")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/comments", issuecomments.Store)).Name("issues.comments.store")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/edit", issuecomments.Edit)).Name("issues.comments.edit")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/edit", issuecomments.Update)).Name("issues.comments.update")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/delete", issuecomments.Delete)).Name("issues.comments.delete")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/delete", issuecomments.Destroy)).Name("issues.comments.destroy")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/hide", issuecommenthides.Store)).Name("issues.comments.hide")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/unhide", issuecommenthides.Destroy)).Name("issues.comments.unhide")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/edit", issues.Edit)).Name("issues.edit")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/edit", issues.Update)).Name("issues.update")
		i18n.Localized(route.Get("/w/{workspace}/issues/{id}/delete", issues.Delete)).Name("issues.delete")
		i18n.Localized(route.Post("/w/{workspace}/issues/{id}/delete", issues.Destroy)).Name("issues.destroy")
		i18n.Localized(route.Get("/w/{workspace}/discussions", discussions.Index)).Name("discussions.index")
		i18n.Localized(route.Get("/w/{workspace}/discussions/new", discussions.Create)).Name("discussions.create")
		i18n.Localized(route.Post("/w/{workspace}/discussions", discussions.Store)).Name("discussions.store")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/edit", discussions.Edit)).Name("discussions.edit")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/edit", discussions.Update)).Name("discussions.update")
		i18n.Localized(route.Get("/w/{workspace}/discussions/fragments/list", discussions.ListFragment)).Name("discussions.fragments.list")
		i18n.Localized(route.Get("/w/{workspace}/discussions/events", discussions.Events)).Name("discussions.events")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}", discussions.Show)).Name("discussions.show")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/markdown", discussions.Markdown)).Name("discussions.markdown")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/events", discussions.DetailEvents)).Name("discussions.events.detail")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/article", discussions.ArticleFragment)).Name("discussions.fragments.article")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/threads", discussions.ThreadsFragment)).Name("discussions.fragments.threads")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/replies", discussions.RepliesFragment)).Name("discussions.fragments.replies")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/comments", discussionposts.Store)).Name("discussions.comments.store")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/comments/{cid}/answer", discussionanswers.Store)).Name("discussions.comments.answer")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussionthreads.Edit)).Name("discussions.threads.edit")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussionthreads.Update)).Name("discussions.threads.update")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussionthreads.Delete)).Name("discussions.threads.delete")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussionthreads.Destroy)).Name("discussions.threads.destroy")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/hide", discussionthreadhides.Store)).Name("discussions.threads.hide")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/unhide", discussionthreadhides.Destroy)).Name("discussions.threads.unhide")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussionreplies.Edit)).Name("discussions.replies.edit")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussionreplies.Update)).Name("discussions.replies.update")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussionreplies.Delete)).Name("discussions.replies.delete")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussionreplies.Destroy)).Name("discussions.replies.destroy")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/hide", discussionreplyhides.Store)).Name("discussions.replies.hide")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/unhide", discussionreplyhides.Destroy)).Name("discussions.replies.unhide")
		i18n.Localized(route.Get("/w/{workspace}/discussions/{id}/delete", discussions.Delete)).Name("discussions.delete")
		i18n.Localized(route.Post("/w/{workspace}/discussions/{id}/delete", discussions.Destroy)).Name("discussions.destroy")
		i18n.Localized(route.Get("/w/{workspace}/labels", labels.Index)).Name("labels.index")
		i18n.Localized(route.Post("/w/{workspace}/labels", labels.Store)).Name("labels.store")
		i18n.Localized(route.Get("/w/{workspace}/labels/{id}/edit", labels.Edit)).Name("labels.edit")
		i18n.Localized(route.Post("/w/{workspace}/labels/{id}/edit", labels.Update)).Name("labels.update")
		i18n.Localized(route.Post("/w/{workspace}/labels/{id}/archive", labelarchives.Store)).Name("labels.archive")

		route.Middleware(lweb.MiddlewareFunc(pullfeature.Enabled)).Group(func(route *routing.Router) {
			i18n.Localized(route.Get("/pulls", pulls.Index)).Name("pulls.index")
			i18n.Localized(route.Get("/pulls/new", pulls.Create)).Name("pulls.create")
			i18n.Localized(route.Post("/pulls", pulls.Store)).Name("pulls.store")
			i18n.Localized(route.Get("/pulls/{id}", pulls.Show)).Name("pulls.show")
			i18n.Localized(route.Get("/pulls/{id}/events", pulls.DetailEvents)).Name("pulls.events.detail")
			i18n.Localized(route.Get("/pulls/{id}/fragments/article", pulls.ArticleFragment)).Name("pulls.fragments.article")
			i18n.Localized(route.Get("/pulls/{id}/fragments/comments", pulls.CommentsFragment)).Name("pulls.fragments.comments")
			i18n.Localized(route.Get("/pulls/{id}/files", pullfiles.Index)).Name("pulls.files")
			i18n.Localized(route.Post("/pulls/{id}/comments", pullcomments.Store)).Name("pulls.comments.store")
			i18n.Localized(route.Post("/pulls/{id}/status", pullstatus.Store)).Name("pulls.status")
			i18n.Localized(route.Post("/pulls/{id}/repair-pin", pullpinrepairs.Store)).Name("pulls.repair-pin")
			i18n.Localized(route.Get("/pulls/{id}/merge", pullmerges.Create)).Name("pulls.merge")
			i18n.Localized(route.Post("/pulls/{id}/merge", pullmerges.Store)).Name("pulls.merge.store")
			i18n.Localized(route.Get("/pulls/{id}/edit", pulls.Edit)).Name("pulls.edit")
			i18n.Localized(route.Post("/pulls/{id}/edit", pulls.Update)).Name("pulls.update")
			i18n.Localized(route.Get("/pulls/{id}/comments/{cid}/edit", pullcomments.Edit)).Name("pulls.comments.edit")
			i18n.Localized(route.Post("/pulls/{id}/comments/{cid}/edit", pullcomments.Update)).Name("pulls.comments.update")
			i18n.Localized(route.Get("/pulls/{id}/comments/{cid}/delete", pullcomments.Delete)).Name("pulls.comments.delete")
			i18n.Localized(route.Post("/pulls/{id}/comments/{cid}/delete", pullcomments.Destroy)).Name("pulls.comments.destroy")
			i18n.Localized(route.Post("/pulls/{id}/comments/{cid}/hide", pullcommenthides.Store)).Name("pulls.comments.hide")
			i18n.Localized(route.Post("/pulls/{id}/comments/{cid}/unhide", pullcommenthides.Destroy)).Name("pulls.comments.unhide")
		})

		// Public assets are exact Laravel routes rather than an outer stdlib
		// mount. Unknown /static paths still fall through to the styled browser
		// fallback, while the resources handler owns cache validators and stale
		// version rejection for exact asset paths.
		for _, path := range resources.StaticPaths() {
			route.Handle(path, resources.StaticHandler()).Without(stateless(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...)
		}

		// Workspace-less compatibility redirects keep the legacy method/body
		// forwarding contract. Register them as standard handlers so Laravel
		// does not parse or consume the body before the redirect.
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			for _, kind := range []string{"issues", "discussions"} {
				route.Handle(method+" /"+kind, compatibility.Collection(legacy, kind)).Without(stateless(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...)
				route.Handle(method+" /"+kind+"/{rest...}", compatibility.Sub(legacy, kind)).Without(stateless(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...)
			}
		}

		// The fallback is a standard handler so Laravel never parses or consumes the
		// body, but it still runs session auth so styled error pages can render
		// the same signed-in header as migrated routes. CSRF validation stays
		// excluded because the fallback performs no state-changing action.
		route.Handle("/{fallback...}", legacy).Without(lmiddleware.ValidateCSRFToken{})
	}
}
