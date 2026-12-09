// Package laravelapp is the Laravel Go front-controller experiment.
// It migrates routes incrementally while delegating everything else to the
// existing net/http handler.
package laravelapp

import (
	"context"
	"html/template"
	"log"
	"log/slog"
	"net/http"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	lmiddleware "go.laravel.com/middleware"
	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/laravelapp/resources"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// appStore is the narrow persistence surface shared by all migrated Laravel
// slices. It still aliases the legacy store; no Laravel ORM/schema ownership
// is implied.
type appStore interface {
	authStore
	labelStore
	issueStore
	discussionStore
	pullStore
}

// securityHeaders applies the same policy as the legacy application to routes
// served by Laravel. Fallback responses also pass through the legacy standard
// middleware; setting the headers here keeps migrated routes covered without
// depending on response-body buffering.
func securityHeaders(r *lweb.Request, next lweb.Next) *lweb.Response {
	res := next(r)
	legacyweb.ApplySecurityHeaders(res.Header)

	return res
}

// PreserveLegacyTrailingSlash routes trailing-slash requests directly to the
// legacy handler. Laravel's kernel normalizes those paths before routing,
// while the legacy ServeMux treats them as distinct (usually 404).
func PreserveLegacyTrailingSlash(app, legacy http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			legacy.ServeHTTP(w, r)
			return
		}

		app.ServeHTTP(w, r)
	})
}

// LiftEventStreamWriteDeadline removes the server-wide write deadline from
// event-stream routes before either front controller starts the response.
// Laravel writes SSE bodies after its handler returns, so unlike the legacy
// stream handlers it has no hook that can lift the deadline itself.
func LiftEventStreamWriteDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") {
			if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
				log.Printf("laravelapp: sse %s: cannot lift write deadline: %v", r.URL.Path, err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// FrontController composes the outer compatibility wrappers shared by the
// server binary and integration tests.
func FrontController(app, legacy http.Handler) http.Handler {
	return LiftEventStreamWriteDeadline(PreserveLegacyTrailingSlash(app, legacy))
}

// New builds the experimental Laravel application. The session encryption key
// is intentionally ephemeral: the experiment does not persist Laravel session
// state across restarts, while the legacy application keeps its own separate
// session cookie.
func New(st appStore, legacy http.Handler, repo PullRepo, hub *events.Hub) (*laravel.App, error) {
	return NewWithLogger(st, legacy, repo, hub, nil)
}

// NewWithLogger is New with an explicit framework logger. The storybook uses
// it to keep request logs out of the captured story body.
func NewWithLogger(st appStore, legacy http.Handler, repo PullRepo, hub *events.Hub, logger *slog.Logger) (*laravel.App, error) {
	return newWithConfigure(st, legacy, repo, hub, logger, nil)
}

// NewStorybook is NewWithLogger for the fixture-only storybook. Debug mode is
// safe there and enables Laravel's disk-backed view loading; basePath is the
// source directory containing resources/views. Production serving continues
// to use New/NewWithLogger with debug pages disabled and embedded views.
func NewStorybook(st appStore, legacy http.Handler, repo PullRepo, hub *events.Hub, logger *slog.Logger, basePath string) (*laravel.App, error) {
	return newWithConfigure(st, legacy, repo, hub, logger, func(cfg *config.Config, _ *config.Env) {
		cfg.App.Debug = true
		cfg.App.BasePath = basePath
	})
}

func newWithConfigure(st appStore, legacy http.Handler, repo PullRepo, hub *events.Hub, logger *slog.Logger, configure func(*config.Config, *config.Env)) (*laravel.App, error) {
	cfg := config.Default()
	cfg.App.Name = "Zatudan"
	cfg.App.Env = config.Local
	// zatudan is a self-hosted local server and already accepts loopback or
	// operator-chosen bind addresses, so Laravel production host pinning cannot
	// know the deployment host here. Keep host checks in local mode, but never
	// enable debug error pages unconditionally.
	cfg.App.Debug = false
	cfg.App.Key = crypt.GenerateKey(cfg.App.Cipher)
	cfg.Session.Cookie = "zatudan_laravel_session"
	// Laravel's session owns only CSRF/flash form state here; legacy auth owns
	// login sessions. The experiment already rotates the encryption key on every
	// restart, so memory sessions have the same durability without putting large
	// flashed markdown bodies into a browser cookie.
	cfg.Session.Driver = "memory"

	workspaces := &Workspaces{store: st, hub: hub}
	labels := &Labels{store: st}
	issues := &Issues{store: st, hub: hub}
	discussions := &Discussions{store: st, hub: hub}
	preview := &Preview{store: st}
	pulls := &Pulls{store: st, repo: repo, hub: hub}
	auth := &Auth{store: st}
	shell := &Shell{store: st}
	compat := &LegacyCompat{store: st, legacy: legacy}

	return laravel.New(laravel.Options{
		Config:    cfg,
		Configure: configure,
		Logger:    logger,
		Errors: lweb.Errors{
			Render: renderError(st),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, cfg *config.Config) {
				localized(route.Get("/", shell.Home)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Name("home")
				localized(route.Get("/locale", shell.Locale)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Name("locale")
				localized(route.Get("/login", auth.LoginForm)).Name("login")
				localized(route.Post("/login", auth.Login)).Name("login.store")
				localized(route.Get("/register", auth.RegisterForm)).Name("register")
				localized(route.Post("/register", auth.Register)).Name("register.store")
				// Until every legacy layout carries a Laravel CSRF token, keep the
				// legacy logout contract: POST only plus the stdlib cross-origin
				// check, not Laravel session CSRF. Otherwise unmigrated pages can
				// submit a tokenless same-origin form and receive 403 without
				// deleting the legacy session.
				localized(route.Post("/logout", auth.Logout).Middleware(lweb.MiddlewareFunc(crossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{})).Name("logout")
				localized(route.Post("/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Limits(lweb.Limits{Body: legacyweb.MaxFormBytes})).Name("preview.store")
				localized(route.Post("/w/{workspace}/preview", preview.Store).Middleware(lweb.MiddlewareFunc(crossOriginOnly)).Without(lmiddleware.StartSession{}, lmiddleware.ValidateCSRFToken{}).Limits(lweb.Limits{Body: legacyweb.MaxFormBytes})).Name("preview.workspace.store")
				localized(route.Get("/workspaces", workspaces.Index)).Name("workspaces.index")
				localized(route.Get("/workspaces/new", workspaces.Create)).Name("workspaces.create")
				localized(route.Post("/workspaces", workspaces.Store)).Name("workspaces.store")
				localized(route.Get("/workspaces/fragments/list", workspaces.ListFragment)).Name("workspaces.fragments.list")
				localized(route.Get("/workspaces/events", workspaces.Events)).Name("workspaces.events")
				localized(route.Get("/w/{workspace}/delete", workspaces.Delete)).Name("workspaces.delete")
				localized(route.Post("/w/{workspace}/delete", workspaces.Destroy)).Name("workspaces.destroy")
				localized(route.Get("/w/{workspace}/issues", issues.Index)).Name("issues.index")
				localized(route.Get("/w/{workspace}/issues/new", issues.Create)).Name("issues.create")
				localized(route.Post("/w/{workspace}/issues", issues.Store)).Name("issues.store")
				localized(route.Get("/w/{workspace}/issues/fragments/list", issues.ListFragment)).Name("issues.fragments.list")
				localized(route.Get("/w/{workspace}/issues/events", issues.Events)).Name("issues.events")
				localized(route.Get("/w/{workspace}/issues/{id}", issues.Show)).Name("issues.show")
				localized(route.Get("/w/{workspace}/issues/{id}/markdown", issues.Markdown)).Name("issues.markdown")
				localized(route.Get("/w/{workspace}/issues/{id}/events", issues.DetailEvents)).Name("issues.events.detail")
				localized(route.Get("/w/{workspace}/issues/{id}/fragments/article", issues.ArticleFragment)).Name("issues.fragments.article")
				localized(route.Get("/w/{workspace}/issues/{id}/fragments/comments", issues.CommentsFragment)).Name("issues.fragments.comments")
				localized(route.Post("/w/{workspace}/issues/{id}/status", issues.UpdateStatus)).Name("issues.status.update")
				localized(route.Post("/w/{workspace}/issues/{id}/comments", issues.StoreComment)).Name("issues.comments.store")
				localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/edit", issues.EditComment)).Name("issues.comments.edit")
				localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/edit", issues.UpdateComment)).Name("issues.comments.update")
				localized(route.Get("/w/{workspace}/issues/{id}/comments/{cid}/delete", issues.DeleteComment)).Name("issues.comments.delete")
				localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/delete", issues.DestroyComment)).Name("issues.comments.destroy")
				localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/hide", issues.HideComment)).Name("issues.comments.hide")
				localized(route.Post("/w/{workspace}/issues/{id}/comments/{cid}/unhide", issues.UnhideComment)).Name("issues.comments.unhide")
				localized(route.Get("/w/{workspace}/issues/{id}/edit", issues.Edit)).Name("issues.edit")
				localized(route.Post("/w/{workspace}/issues/{id}/edit", issues.Update)).Name("issues.update")
				localized(route.Get("/w/{workspace}/issues/{id}/delete", issues.Delete)).Name("issues.delete")
				localized(route.Post("/w/{workspace}/issues/{id}/delete", issues.Destroy)).Name("issues.destroy")
				localized(route.Get("/w/{workspace}/discussions", discussions.Index)).Name("discussions.index")
				localized(route.Get("/w/{workspace}/discussions/new", discussions.Create)).Name("discussions.create")
				localized(route.Post("/w/{workspace}/discussions", discussions.Store)).Name("discussions.store")
				localized(route.Get("/w/{workspace}/discussions/{id}/edit", discussions.Edit)).Name("discussions.edit")
				localized(route.Post("/w/{workspace}/discussions/{id}/edit", discussions.Update)).Name("discussions.update")
				localized(route.Get("/w/{workspace}/discussions/fragments/list", discussions.ListFragment)).Name("discussions.fragments.list")
				localized(route.Get("/w/{workspace}/discussions/events", discussions.Events)).Name("discussions.events")
				localized(route.Get("/w/{workspace}/discussions/{id}", discussions.Show)).Name("discussions.show")
				localized(route.Get("/w/{workspace}/discussions/{id}/markdown", discussions.Markdown)).Name("discussions.markdown")
				localized(route.Get("/w/{workspace}/discussions/{id}/events", discussions.DetailEvents)).Name("discussions.events.detail")
				localized(route.Get("/w/{workspace}/discussions/{id}/fragments/article", discussions.ArticleFragment)).Name("discussions.fragments.article")
				localized(route.Get("/w/{workspace}/discussions/{id}/fragments/threads", discussions.ThreadsFragment)).Name("discussions.fragments.threads")
				localized(route.Get("/w/{workspace}/discussions/{id}/fragments/replies", discussions.RepliesFragment)).Name("discussions.fragments.replies")
				localized(route.Post("/w/{workspace}/discussions/{id}/comments", discussions.StorePost)).Name("discussions.comments.store")
				localized(route.Post("/w/{workspace}/discussions/{id}/comments/{cid}/answer", discussions.UpdateAnswer)).Name("discussions.comments.answer")
				localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussions.EditThread)).Name("discussions.threads.edit")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/edit", discussions.UpdateThread)).Name("discussions.threads.update")
				localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussions.DeleteThread)).Name("discussions.threads.delete")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/delete", discussions.DestroyThread)).Name("discussions.threads.destroy")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/hide", discussions.HideThread)).Name("discussions.threads.hide")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/unhide", discussions.UnhideThread)).Name("discussions.threads.unhide")
				localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussions.EditReply)).Name("discussions.replies.edit")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/edit", discussions.UpdateReply)).Name("discussions.replies.update")
				localized(route.Get("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussions.DeleteReply)).Name("discussions.replies.delete")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/delete", discussions.DestroyReply)).Name("discussions.replies.destroy")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/hide", discussions.HideReply)).Name("discussions.replies.hide")
				localized(route.Post("/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/unhide", discussions.UnhideReply)).Name("discussions.replies.unhide")
				localized(route.Get("/w/{workspace}/discussions/{id}/delete", discussions.Delete)).Name("discussions.delete")
				localized(route.Post("/w/{workspace}/discussions/{id}/delete", discussions.Destroy)).Name("discussions.destroy")
				localized(route.Get("/w/{workspace}/labels", labels.Index)).Name("labels.index")
				localized(route.Post("/w/{workspace}/labels", labels.Store)).Name("labels.store")
				localized(route.Get("/w/{workspace}/labels/{id}/edit", labels.Edit)).Name("labels.edit")
				localized(route.Post("/w/{workspace}/labels/{id}/edit", labels.Update)).Name("labels.update")
				localized(route.Post("/w/{workspace}/labels/{id}/archive", labels.Archive)).Name("labels.archive")

				if repo != nil {
					localized(route.Get("/pulls", pulls.Index)).Name("pulls.index")
					localized(route.Get("/pulls/new", pulls.Create)).Name("pulls.create")
					localized(route.Post("/pulls", pulls.Store)).Name("pulls.store")
					localized(route.Get("/pulls/{id}", pulls.Show)).Name("pulls.show")
					localized(route.Get("/pulls/{id}/events", pulls.DetailEvents)).Name("pulls.events.detail")
					localized(route.Get("/pulls/{id}/fragments/article", pulls.ArticleFragment)).Name("pulls.fragments.article")
					localized(route.Get("/pulls/{id}/fragments/comments", pulls.CommentsFragment)).Name("pulls.fragments.comments")
					localized(route.Get("/pulls/{id}/files", pulls.Files)).Name("pulls.files")
					localized(route.Post("/pulls/{id}/comments", pulls.StoreComment)).Name("pulls.comments.store")
					localized(route.Post("/pulls/{id}/status", pulls.UpdateStatus)).Name("pulls.status")
					localized(route.Post("/pulls/{id}/repair-pin", pulls.RepairPin)).Name("pulls.repair-pin")
					localized(route.Get("/pulls/{id}/merge", pulls.MergeForm)).Name("pulls.merge")
					localized(route.Post("/pulls/{id}/merge", pulls.Merge)).Name("pulls.merge.store")
					localized(route.Get("/pulls/{id}/edit", pulls.Edit)).Name("pulls.edit")
					localized(route.Post("/pulls/{id}/edit", pulls.Update)).Name("pulls.update")
					localized(route.Get("/pulls/{id}/comments/{cid}/edit", pulls.EditComment)).Name("pulls.comments.edit")
					localized(route.Post("/pulls/{id}/comments/{cid}/edit", pulls.UpdateComment)).Name("pulls.comments.update")
					localized(route.Get("/pulls/{id}/comments/{cid}/delete", pulls.DeleteComment)).Name("pulls.comments.delete")
					localized(route.Post("/pulls/{id}/comments/{cid}/delete", pulls.DestroyComment)).Name("pulls.comments.destroy")
					localized(route.Post("/pulls/{id}/comments/{cid}/hide", pulls.HideComment)).Name("pulls.comments.hide")
					localized(route.Post("/pulls/{id}/comments/{cid}/unhide", pulls.UnhideComment)).Name("pulls.comments.unhide")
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
			},
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return viewFuncs(ctx, repo != nil)
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// The legacy application has no method spoofing or browser CORS
			// surface. Laravel's zero-value CORS middleware opens /api/* to
			// every origin, so keeping framework defaults here would change
			// the fallback API's security posture.
			m.Global.Remove(lmiddleware.SecurityHeaders{}, lmiddleware.HandleCORS{}, lmiddleware.SpoofMethods{})
			m.Replace(lmiddleware.EncryptCookies{Except: []string{"session", "lang", "zatudan_draft_posted"}})
			// Diff paths are exact git bytes, not prose input. Trimming a hidden
			// path field can retarget or reject comments on filenames with edge
			// whitespace.
			m.Replace(lmiddleware.TrimStrings{Except: []string{"path"}})
			m.Global.Prepend(lweb.MiddlewareFunc(securityHeaders))
		},
	})
}
