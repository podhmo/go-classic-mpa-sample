// Package routes registers the browser routes owned by the Laravel front controller.
package routes

import (
	"net/http"

	"go.laravel.com/config"
	lmiddleware "go.laravel.com/middleware"
	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/laravelapp"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// Web returns the web route registration callback. The handlers are still
// composed in internal/laravelapp during the package-splitting migration.
func Web(h laravelapp.Handlers, legacy http.Handler) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		workspaces := h.Workspaces
		labels := h.Labels
		issues := h.Issues
		discussions := h.Discussions
		preview := h.Preview
		pulls := h.Pulls
		auth := h.Auth
		shell := h.Shell
		compat := h.Compat

		laravelapp.Localized(route.Get("/", shell.Home)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Name("home")
		laravelapp.Localized(route.Get("/locale", shell.Locale)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Name("locale")
		laravelapp.Localized(route.Get("/login", auth.LoginForm)).Name("login")
		laravelapp.Localized(route.Post("/login", auth.Login)).Name("login.store")
		laravelapp.Localized(route.Get("/register", auth.RegisterForm)).Name("register")
		laravelapp.Localized(route.Post("/register", auth.Register)).Name("register.store")
		// Until every legacy layout carries a Laravel CSRF token, keep the
		// legacy logout contract: POST only plus the stdlib cross-origin
		// check, not Laravel session CSRF. Otherwise unmigrated pages can
		// submit a tokenless same-origin form and receive 403 without
		// deleting the legacy session.
		laravelapp.Localized(route.Post("/logout", auth.Logout).Middleware(lweb.MiddlewareFunc(laravelapp.CrossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})).Name("logout")
		laravelapp.Localized(route.Post("/preview", preview.Store).Middleware(lweb.MiddlewareFunc(laravelapp.CrossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Limits(lweb.Limits{Body: legacyweb.MaxFormBytes})).Name("preview.store")
		laravelapp.Localized(route.Post("/w/{workspace}/preview", preview.Store).Middleware(lweb.MiddlewareFunc(laravelapp.CrossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Limits(lweb.Limits{Body: legacyweb.MaxFormBytes})).Name("preview.workspace.store")
		laravelapp.Localized(route.Get("/workspaces", workspaces.Index)).Name("workspaces.index")
		laravelapp.Localized(route.Get("/workspaces/new", workspaces.Create)).Name("workspaces.create")
		laravelapp.Localized(route.Post("/workspaces", workspaces.Store)).Name("workspaces.store")
		laravelapp.Localized(route.Get("/workspaces/fragments/list", workspaces.ListFragment)).Name("workspaces.fragments.list")
		laravelapp.Localized(route.Get("/workspaces/events", workspaces.Events)).Name("workspaces.events")
		laravelapp.Localized(route.Get("/w/{workspace}/delete", workspaces.Delete)).Name("workspaces.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/delete", workspaces.Destroy)).Name("workspaces.destroy")
		laravelapp.Localized(route.Get("/w/{workspace}/issues", issues.Index)).Name("issues.index")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/new", issues.Create)).Name("issues.create")
		laravelapp.Localized(route.Post("/w/{workspace}/issues", issues.Store)).Name("issues.store")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/fragments/list", issues.ListFragment)).Name("issues.fragments.list")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/events", issues.Events)).Name("issues.events")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}", issues.Show)).Name("issues.show")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/markdown", issues.Markdown)).Name("issues.markdown")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/events", issues.DetailEvents)).Name("issues.events.detail")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/fragments/article", issues.ArticleFragment)).Name("issues.fragments.article")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/fragments/comments", issues.CommentsFragment)).Name("issues.fragments.comments")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/status", issues.UpdateStatus)).Name("issues.status.update")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/comments", issues.StoreComment)).Name("issues.comments.store")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/edit", issues.EditComment)).Name("issues.comments.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/edit", issues.UpdateComment)).Name("issues.comments.update")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/delete", issues.DeleteComment)).Name("issues.comments.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/delete", issues.DestroyComment)).Name("issues.comments.destroy")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/hide", issues.HideComment)).Name("issues.comments.hide")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/unhide", issues.UnhideComment)).Name("issues.comments.unhide")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/edit", issues.Edit)).Name("issues.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/edit", issues.Update)).Name("issues.update")
		laravelapp.Localized(route.Get("/w/{workspace}/issues/{id}/delete", issues.Delete)).Name("issues.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/issues/{id}/delete", issues.Destroy)).Name("issues.destroy")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions", discussions.Index)).Name("discussions.index")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/new", discussions.Create)).Name("discussions.create")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions", discussions.Store)).Name("discussions.store")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/edit", discussions.Edit)).Name("discussions.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/edit", discussions.Update)).Name("discussions.update")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/fragments/list", discussions.ListFragment)).Name("discussions.fragments.list")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/events", discussions.Events)).Name("discussions.events")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}", discussions.Show)).Name("discussions.show")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/markdown", discussions.Markdown)).Name("discussions.markdown")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/events", discussions.DetailEvents)).Name("discussions.events.detail")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/article", discussions.ArticleFragment)).Name("discussions.fragments.article")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/threads", discussions.ThreadsFragment)).Name("discussions.fragments.threads")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/fragments/replies", discussions.RepliesFragment)).Name("discussions.fragments.replies")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/comments", discussions.StorePost)).Name("discussions.comments.store")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/comments/{cid}/answer", discussions.UpdateAnswer)).Name("discussions.comments.answer")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussions.EditThread)).Name("discussions.threads.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussions.UpdateThread)).Name("discussions.threads.update")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussions.DeleteThread)).Name("discussions.threads.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussions.DestroyThread)).Name("discussions.threads.destroy")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/hide", discussions.HideThread)).Name("discussions.threads.hide")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/unhide", discussions.UnhideThread)).Name("discussions.threads.unhide")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussions.EditReply)).Name("discussions.replies.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussions.UpdateReply)).Name("discussions.replies.update")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussions.DeleteReply)).Name("discussions.replies.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussions.DestroyReply)).Name("discussions.replies.destroy")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/hide", discussions.HideReply)).Name("discussions.replies.hide")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/unhide", discussions.UnhideReply)).Name("discussions.replies.unhide")
		laravelapp.Localized(route.Get("/w/{workspace}/discussions/{id}/delete", discussions.Delete)).Name("discussions.delete")
		laravelapp.Localized(route.Post("/w/{workspace}/discussions/{id}/delete", discussions.Destroy)).Name("discussions.destroy")
		laravelapp.Localized(route.Get("/w/{workspace}/labels", labels.Index)).Name("labels.index")
		laravelapp.Localized(route.Post("/w/{workspace}/labels", labels.Store)).Name("labels.store")
		laravelapp.Localized(route.Get("/w/{workspace}/labels/{id}/edit", labels.Edit)).Name("labels.edit")
		laravelapp.Localized(route.Post("/w/{workspace}/labels/{id}/edit", labels.Update)).Name("labels.update")
		laravelapp.Localized(route.Post("/w/{workspace}/labels/{id}/archive", labels.Archive)).Name("labels.archive")

		if h.PullsOn {
			laravelapp.Localized(route.Get("/pulls", pulls.Index)).Name("pulls.index")
			laravelapp.Localized(route.Get("/pulls/new", pulls.Create)).Name("pulls.create")
			laravelapp.Localized(route.Post("/pulls", pulls.Store)).Name("pulls.store")
			laravelapp.Localized(route.Get("/pulls/{id}", pulls.Show)).Name("pulls.show")
			laravelapp.Localized(route.Get("/pulls/{id}/events", pulls.DetailEvents)).Name("pulls.events.detail")
			laravelapp.Localized(route.Get("/pulls/{id}/fragments/article", pulls.ArticleFragment)).Name("pulls.fragments.article")
			laravelapp.Localized(route.Get("/pulls/{id}/fragments/comments", pulls.CommentsFragment)).Name("pulls.fragments.comments")
			laravelapp.Localized(route.Get("/pulls/{id}/files", pulls.Files)).Name("pulls.files")
			laravelapp.Localized(route.Post("/pulls/{id}/comments", pulls.StoreComment)).Name("pulls.comments.store")
			laravelapp.Localized(route.Post("/pulls/{id}/status", pulls.UpdateStatus)).Name("pulls.status")
			laravelapp.Localized(route.Post("/pulls/{id}/repair-pin", pulls.RepairPin)).Name("pulls.repair-pin")
			laravelapp.Localized(route.Get("/pulls/{id}/merge", pulls.MergeForm)).Name("pulls.merge")
			laravelapp.Localized(route.Post("/pulls/{id}/merge", pulls.Merge)).Name("pulls.merge.store")
			laravelapp.Localized(route.Get("/pulls/{id}/edit", pulls.Edit)).Name("pulls.edit")
			laravelapp.Localized(route.Post("/pulls/{id}/edit", pulls.Update)).Name("pulls.update")
			laravelapp.Localized(route.Get("/pulls/{id}/comments/{cid}/edit", pulls.EditComment)).Name("pulls.comments.edit")
			laravelapp.Localized(route.Post("/pulls/{id}/comments/{cid}/edit", pulls.UpdateComment)).Name("pulls.comments.update")
			laravelapp.Localized(route.Get("/pulls/{id}/comments/{cid}/delete", pulls.DeleteComment)).Name("pulls.comments.delete")
			laravelapp.Localized(route.Post("/pulls/{id}/comments/{cid}/delete", pulls.DestroyComment)).Name("pulls.comments.destroy")
			laravelapp.Localized(route.Post("/pulls/{id}/comments/{cid}/hide", pulls.HideComment)).Name("pulls.comments.hide")
			laravelapp.Localized(route.Post("/pulls/{id}/comments/{cid}/unhide", pulls.UnhideComment)).Name("pulls.comments.unhide")
		}

		// Workspace-less compatibility redirects keep the legacy method/body
		// forwarding contract. Register them as standard handlers so Laravel
		// does not parse or consume the body before the redirect.
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			for _, kind := range []string{"issues", "discussions"} {
				route.Handle(method+" /"+kind, compat.Collection(kind)).Without(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})
				route.Handle(method+" /"+kind+"/{rest...}", compat.Sub(kind)).Without(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})
			}
		}

		route.Handle("/{fallback...}", legacy).Without(lmiddleware.EncryptCookies{}, lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})
	}
}
