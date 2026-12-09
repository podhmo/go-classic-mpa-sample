// Package bootstrap wires the Laravel application for zatudan.
package bootstrap

import (
	"context"
	"html/template"
	"log/slog"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	lmiddleware "go.laravel.com/middleware"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/routes"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/viewfuncs"
)

// Dependencies are the application services and compatibility adapters that
// bootstrap wires into the Laravel application. They remain injected while
// persistence, git, and the legacy API/static adapter move behind services.
type Dependencies struct {
	Store     services.Store
	Legacy    http.Handler
	Repo      services.PullRepo
	Hub       *events.Hub
	Logger    *slog.Logger
	Configure func(*config.Config, *config.Env)
}

func New(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub) (*laravel.App, error) {
	return NewWithLogger(st, legacy, repo, hub, nil)
}

func NewWithLogger(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger) (*laravel.App, error) {
	return newWithConfigure(st, legacy, repo, hub, logger, nil)
}

func NewStorybook(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger, basePath string) (*laravel.App, error) {
	return newWithConfigure(st, legacy, repo, hub, logger, func(cfg *config.Config, _ *config.Env) {
		cfg.App.Debug = true
		cfg.App.BasePath = basePath
	})
}

func newWithConfigure(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger, configure func(*config.Config, *config.Env)) (*laravel.App, error) {
	return laravel.New(Options(Dependencies{
		Store:     st,
		Legacy:    legacy,
		Repo:      repo,
		Hub:       hub,
		Logger:    logger,
		Configure: configure,
	}))
}

// Options assembles Laravel's application options. The signature carries
// dependencies explicitly during the migration; once persistence and git are
// application services, the no-argument skeleton shape can be restored.
func Options(deps Dependencies) laravel.Options {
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

	compat := compatibility.New(deps.Store, deps.Legacy)

	return laravel.Options{
		Config:    cfg,
		Configure: deps.Configure,
		Logger:    deps.Logger,
		Errors: lweb.Errors{
			Render: apperror.Render(deps.Store),
		},
		Routes: laravel.Routes{
			Web: routes.Web(compat, deps.Legacy, deps.Repo != nil),
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return viewfuncs.New(ctx, deps.Repo != nil)
		},
		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			return services.New(env, app, services.Dependencies{
				Store: deps.Store,
				Pulls: deps.Repo,
				Hub:   deps.Hub,
			})
		}),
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
	}
}
