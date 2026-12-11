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
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/pullfeature"
)

// Web registers the production web route table.
func Web(route *routing.Router, cfg *config.Config) {
	WebWithFallback(fallback.NotFound())(route, cfg)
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
		authRoutes := route
		loginForm := auth.LoginForm
		registerForm := auth.RegisterForm
		if inertiaexp.Enabled() {
			authRoutes = authRoutes.Middleware(inertiaexp.Middleware())
			loginForm = auth.LoginFormInertia
			registerForm = auth.RegisterFormInertia
		}
		i18n.Localized(authRoutes.Get("/login", loginForm)).Name("login")
		i18n.Localized(authRoutes.Post("/login", auth.Login)).Name("login.store")
		i18n.Localized(authRoutes.Get("/register", registerForm)).Name("register")
		i18n.Localized(authRoutes.Post("/register", auth.Register)).Name("register.store")
		// Until every legacy layout carries a Laravel CSRF token, keep the
		// legacy logout contract: POST only plus the stdlib cross-origin
		// check, not Laravel session CSRF. Otherwise unmigrated pages can
		// submit a tokenless same-origin form and receive 403 without
		// deleting the legacy session.
		i18n.Localized(route.Post("/logout", auth.Logout).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(lmiddleware.ValidateCSRFToken{})).Name("logout")
		i18n.Localized(route.Post("/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Limits(lweb.Limits{Body: inputlimits.MaxFormBytes})).Name("preview.store")
		scoped := route.Prefix("/w/{workspace}").Where("id", routing.Number).Where("cid", routing.Number).Where("tid", routing.Number)
		i18n.Localized(scoped.Post("/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossorigin.Only)).Without(stateless(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...).Limits(lweb.Limits{Body: inputlimits.MaxFormBytes})).Name("preview.workspace.store")
		workspaceRoutes := route.Prefix("/workspaces").Name("workspaces.")
		workspaceClassicRoutes := route.Prefix("/workspaces").Name("workspaces.")
		workspaceDeleteScoped := scoped
		workspaceIndex := workspaces.Index
		workspaceCreate := workspaces.Create
		workspaceDelete := workspaces.Delete
		if inertiaexp.Enabled() {
			workspaceRoutes = workspaceRoutes.Middleware(inertiaexp.Middleware())
			workspaceDeleteScoped = workspaceDeleteScoped.Middleware(inertiaexp.Middleware())
			workspaceIndex = workspaces.IndexInertia
			workspaceCreate = workspaces.CreateInertia
			workspaceDelete = workspaces.DeleteInertia
		}
		i18n.Localized(workspaceRoutes.Get("/", workspaceIndex)).Name("index")
		i18n.Localized(workspaceRoutes.Get("/new", workspaceCreate)).Name("create")
		i18n.Localized(workspaceRoutes.Post("/", workspaces.Store)).Name("store")
		i18n.Localized(workspaceClassicRoutes.Get("/fragments/list", workspaces.ListFragment)).Name("fragments.list")
		i18n.Localized(workspaceClassicRoutes.Get("/events", workspaces.Events)).Name("events")
		i18n.Localized(workspaceDeleteScoped.Get("/delete", workspaceDelete)).Name("workspaces.delete")
		i18n.Localized(workspaceDeleteScoped.Post("/delete", workspaces.Destroy)).Name("workspaces.destroy")
		issueIndex := issues.Index
		issueCreate := issues.Create
		issueShow := issues.Show
		issueEdit := issues.Edit
		issueScoped := scoped
		if inertiaexp.Enabled() {
			issueScoped = issueScoped.Middleware(inertiaexp.Middleware())
			issueIndex = issues.IndexInertia
			issueCreate = issues.CreateInertia
			issueShow = issues.ShowInertia
			issueEdit = issues.EditInertia
		}
		issueRoutes := issueScoped.Prefix("/issues").Name("issues.")
		issueClassicRoutes := scoped.Prefix("/issues").Name("issues.")
		i18n.Localized(issueRoutes.Get("/", issueIndex)).Name("index")
		i18n.Localized(issueRoutes.Get("/new", issueCreate)).Name("create")
		i18n.Localized(issueRoutes.Post("/", issues.Store)).Name("store")
		i18n.Localized(issueClassicRoutes.Get("/fragments/list", issues.ListFragment)).Name("fragments.list")
		i18n.Localized(issueClassicRoutes.Get("/events", issues.Events)).Name("events")
		i18n.Localized(issueRoutes.Get("/{id}", issueShow)).Name("show")
		i18n.Localized(issueClassicRoutes.Get("/{id}/markdown", issues.Markdown)).Name("markdown")
		i18n.Localized(issueClassicRoutes.Get("/{id}/events", issues.DetailEvents)).Name("events.detail")
		i18n.Localized(issueClassicRoutes.Get("/{id}/fragments/article", issues.ArticleFragment)).Name("fragments.article")
		i18n.Localized(issueClassicRoutes.Get("/{id}/fragments/comments", issues.CommentsFragment)).Name("fragments.comments")
		i18n.Localized(issueRoutes.Post("/{id}/status", issuestatus.Store)).Name("status.update")
		i18n.Localized(issueRoutes.Post("/{id}/comments", issuecomments.Store)).Name("comments.store")
		i18n.Localized(issueClassicRoutes.Get("/{id}/comments/{cid}/edit", issuecomments.Edit)).Name("comments.edit")
		i18n.Localized(issueRoutes.Post("/{id}/comments/{cid}/edit", issuecomments.Update)).Name("comments.update")
		i18n.Localized(issueClassicRoutes.Get("/{id}/comments/{cid}/delete", issuecomments.Delete)).Name("comments.delete")
		i18n.Localized(issueRoutes.Post("/{id}/comments/{cid}/delete", issuecomments.Destroy)).Name("comments.destroy")
		i18n.Localized(issueRoutes.Post("/{id}/comments/{cid}/hide", issuecommenthides.Store)).Name("comments.hide")
		i18n.Localized(issueRoutes.Post("/{id}/comments/{cid}/unhide", issuecommenthides.Destroy)).Name("comments.unhide")
		i18n.Localized(issueRoutes.Get("/{id}/edit", issueEdit)).Name("edit")
		i18n.Localized(issueRoutes.Post("/{id}/edit", issues.Update)).Name("update")
		i18n.Localized(issueClassicRoutes.Get("/{id}/delete", issues.Delete)).Name("delete")
		i18n.Localized(issueRoutes.Post("/{id}/delete", issues.Destroy)).Name("destroy")
		discussionRoutes := scoped.Prefix("/discussions").Name("discussions.")
		i18n.Localized(discussionRoutes.Get("/", discussions.Index)).Name("index")
		i18n.Localized(discussionRoutes.Get("/new", discussions.Create)).Name("create")
		i18n.Localized(discussionRoutes.Post("/", discussions.Store)).Name("store")
		i18n.Localized(discussionRoutes.Get("/{id}/edit", discussions.Edit)).Name("edit")
		i18n.Localized(discussionRoutes.Post("/{id}/edit", discussions.Update)).Name("update")
		i18n.Localized(discussionRoutes.Get("/fragments/list", discussions.ListFragment)).Name("fragments.list")
		i18n.Localized(discussionRoutes.Get("/events", discussions.Events)).Name("events")
		i18n.Localized(discussionRoutes.Get("/{id}", discussions.Show)).Name("show")
		i18n.Localized(discussionRoutes.Get("/{id}/markdown", discussions.Markdown)).Name("markdown")
		i18n.Localized(discussionRoutes.Get("/{id}/events", discussions.DetailEvents)).Name("events.detail")
		i18n.Localized(discussionRoutes.Get("/{id}/fragments/article", discussions.ArticleFragment)).Name("fragments.article")
		i18n.Localized(discussionRoutes.Get("/{id}/fragments/threads", discussions.ThreadsFragment)).Name("fragments.threads")
		i18n.Localized(discussionRoutes.Get("/{id}/fragments/replies", discussions.RepliesFragment)).Name("fragments.replies")
		i18n.Localized(discussionRoutes.Post("/{id}/comments", discussionposts.Store)).Name("comments.store")
		i18n.Localized(discussionRoutes.Post("/{id}/comments/{cid}/answer", discussionanswers.Store)).Name("comments.answer")
		i18n.Localized(discussionRoutes.Get("/{id}/threads/{tid}/edit", discussionthreads.Edit)).Name("threads.edit")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/edit", discussionthreads.Update)).Name("threads.update")
		i18n.Localized(discussionRoutes.Get("/{id}/threads/{tid}/delete", discussionthreads.Delete)).Name("threads.delete")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/delete", discussionthreads.Destroy)).Name("threads.destroy")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/hide", discussionthreadhides.Store)).Name("threads.hide")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/unhide", discussionthreadhides.Destroy)).Name("threads.unhide")
		i18n.Localized(discussionRoutes.Get("/{id}/threads/{tid}/comments/{cid}/edit", discussionreplies.Edit)).Name("replies.edit")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/comments/{cid}/edit", discussionreplies.Update)).Name("replies.update")
		i18n.Localized(discussionRoutes.Get("/{id}/threads/{tid}/comments/{cid}/delete", discussionreplies.Delete)).Name("replies.delete")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/comments/{cid}/delete", discussionreplies.Destroy)).Name("replies.destroy")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/comments/{cid}/hide", discussionreplyhides.Store)).Name("replies.hide")
		i18n.Localized(discussionRoutes.Post("/{id}/threads/{tid}/comments/{cid}/unhide", discussionreplyhides.Destroy)).Name("replies.unhide")
		i18n.Localized(discussionRoutes.Get("/{id}/delete", discussions.Delete)).Name("delete")
		i18n.Localized(discussionRoutes.Post("/{id}/delete", discussions.Destroy)).Name("destroy")
		labelRoutes := scoped.Prefix("/labels").Name("labels.")
		i18n.Localized(labelRoutes.Get("/", labels.Index)).Name("index")
		i18n.Localized(labelRoutes.Post("/", labels.Store)).Name("store")
		i18n.Localized(labelRoutes.Get("/{id}/edit", labels.Edit)).Name("edit")
		i18n.Localized(labelRoutes.Post("/{id}/edit", labels.Update)).Name("update")
		i18n.Localized(labelRoutes.Post("/{id}/archive", labelarchives.Store)).Name("archive")

		route.Middleware(lweb.MiddlewareFunc(pullfeature.Enabled)).Group(func(route *routing.Router) {
			pull := route.Prefix("/pulls").Name("pulls.").Where("id", routing.Number).Where("cid", routing.Number)
			i18n.Localized(pull.Get("/", pulls.Index)).Name("index")
			i18n.Localized(pull.Get("/new", pulls.Create)).Name("create")
			i18n.Localized(pull.Post("/", pulls.Store)).Name("store")
			i18n.Localized(pull.Get("/{id}", pulls.Show)).Name("show")
			i18n.Localized(pull.Get("/{id}/events", pulls.DetailEvents)).Name("events.detail")
			i18n.Localized(pull.Get("/{id}/fragments/article", pulls.ArticleFragment)).Name("fragments.article")
			i18n.Localized(pull.Get("/{id}/fragments/comments", pulls.CommentsFragment)).Name("fragments.comments")
			i18n.Localized(pull.Get("/{id}/files", pullfiles.Index)).Name("files")
			i18n.Localized(pull.Post("/{id}/comments", pullcomments.Store)).Name("comments.store")
			i18n.Localized(pull.Post("/{id}/status", pullstatus.Store)).Name("status")
			i18n.Localized(pull.Post("/{id}/repair-pin", pullpinrepairs.Store)).Name("repair-pin")
			i18n.Localized(pull.Get("/{id}/merge", pullmerges.Create)).Name("merge")
			i18n.Localized(pull.Post("/{id}/merge", pullmerges.Store)).Name("merge.store")
			i18n.Localized(pull.Get("/{id}/edit", pulls.Edit)).Name("edit")
			i18n.Localized(pull.Post("/{id}/edit", pulls.Update)).Name("update")
			i18n.Localized(pull.Get("/{id}/comments/{cid}/edit", pullcomments.Edit)).Name("comments.edit")
			i18n.Localized(pull.Post("/{id}/comments/{cid}/edit", pullcomments.Update)).Name("comments.update")
			i18n.Localized(pull.Get("/{id}/comments/{cid}/delete", pullcomments.Delete)).Name("comments.delete")
			i18n.Localized(pull.Post("/{id}/comments/{cid}/delete", pullcomments.Destroy)).Name("comments.destroy")
			i18n.Localized(pull.Post("/{id}/comments/{cid}/hide", pullcommenthides.Store)).Name("comments.hide")
			i18n.Localized(pull.Post("/{id}/comments/{cid}/unhide", pullcommenthides.Destroy)).Name("comments.unhide")
		})

		// Public assets are exact Laravel routes rather than an outer stdlib
		// mount. Unknown /static paths still fall through to the styled browser
		// fallback, while the resources handler owns cache validators and stale
		// version rejection for exact asset paths.
		for _, path := range resources.StaticPaths() {
			route.Handle(path, resources.StaticHandler()).Without(stateless(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...)
		}
		if inertiaexp.Enabled() {
			route.Handle("GET /build/{path...}", resources.BuildHandler()).Without(stateless(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})...)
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
