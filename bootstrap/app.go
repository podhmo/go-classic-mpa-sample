// Package bootstrap wires the Laravel application for zatudan.
package bootstrap

import (
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	laravel "go.laravel.com"
	laravelauth "go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	lmiddleware "go.laravel.com/middleware"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/routes"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/authbridge"
	"github.com/podhmo/go-classic-mpa-sample/support/viewfuncs"
)

// Dependencies are the application services and compatibility adapters that
// bootstrap wires into the Laravel application. They remain injected while
// persistence, git, and the legacy API/static adapter move behind services.
type Dependencies struct {
	Store       services.Store
	Legacy      http.Handler
	Repo        services.PullRepo
	Hub         *events.Hub
	Logger      *slog.Logger
	DatabaseURL string
	Database    *db.DB
	AppKey      string
	Configure   func(*config.Config, *config.Env)
}

// Database is the shared SQLite handle used by both the strangler-era store
// and Laravel's model/session layer. Keeping one pool matters before write
// paths move onto db.Transaction: separate pools could not share a transaction.
type Database struct {
	URL   string
	DB    *db.DB
	Store *store.Store
}

// OpenDatabase opens the application database through Laravel's sqlite driver,
// then layers the legacy store schema on the same pool. The caller owns Close.
func OpenDatabase(databaseURL string) (*Database, error) {
	ldb, err := db.Open(db.Config{URL: databaseURL}, sqlite.Driver)
	if err != nil {
		return nil, err
	}
	st, err := store.FromDB(ldb.Pool())
	if err != nil {
		_ = ldb.Close()
		return nil, err
	}
	return &Database{URL: databaseURL, DB: ldb, Store: st}, nil
}

// Close closes the shared database pool.
func (d *Database) Close() error {
	return d.DB.Close()
}

func New(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub) (*laravel.App, error) {
	return NewWithLogger(st, legacy, repo, hub, nil)
}

func NewWithLogger(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger) (*laravel.App, error) {
	return newWithConfigure(st, legacy, repo, hub, logger, "", nil, "", nil)
}

// NewWithDatabase is New with Laravel's database connection set to the same
// pool already used by the legacy store. The session store uses it during the
// persistence migration; models move onto it resource by resource.
func NewWithDatabase(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, database *Database) (*laravel.App, error) {
	key, err := persistentAppKey(database.URL)
	if err != nil {
		return nil, err
	}
	return newWithConfigure(st, legacy, repo, hub, nil, database.URL, database.DB, key, nil)
}

func NewStorybook(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger, database *Database, basePath string) (*laravel.App, error) {
	key, err := persistentAppKey(database.URL)
	if err != nil {
		return nil, err
	}
	return newWithConfigure(st, legacy, repo, hub, logger, database.URL, database.DB, key, func(cfg *config.Config, _ *config.Env) {
		cfg.App.Debug = true
		cfg.App.BasePath = basePath
	})
}

func newWithConfigure(st services.Store, legacy http.Handler, repo services.PullRepo, hub *events.Hub, logger *slog.Logger, databaseURL string, database *db.DB, appKey string, configure func(*config.Config, *config.Env)) (*laravel.App, error) {
	app, err := laravel.New(Options(Dependencies{
		Store:       st,
		Legacy:      legacy,
		Repo:        repo,
		Hub:         hub,
		Logger:      logger,
		DatabaseURL: databaseURL,
		Database:    database,
		AppKey:      appKey,
		Configure:   configure,
	}))
	if err != nil {
		return nil, err
	}
	if databaseURL == "" {
		return app, nil
	}
	// zatudan's operational contract is store.Open-style automatic migration,
	// not a separate deploy command. Laravel-owned tables therefore migrate at
	// startup too, while remaining ordinary forward-only Laravel migrations.
	ctx := app.Context(context.Background())
	if _, err := (db.Migrator{DB: db.From(ctx), Migrations: migrations.All}).Migrate(ctx); err != nil {
		_ = app.Close()
		return nil, err
	}
	return app, nil
}

// persistentAppKey loads or creates the encryption key belonging to one
// SQLite database. zatudan is often launched as a bare local binary without a
// .env file, so a process-random APP_KEY would silently invalidate every
// encrypted session cookie on restart. The key lives next to the database
// with owner-only permissions; operators can still override it with APP_KEY.
func persistentAppKey(databaseURL string) (string, error) {
	if key := os.Getenv("APP_KEY"); key != "" {
		return key, nil
	}
	path := sqliteDatabasePath(databaseURL)
	if path == "" || path == ":memory:" {
		return crypt.GenerateKey(crypt.AES256CBC), nil
	}
	keyPath := filepath.Clean(path) + ".key"
	if key, err := os.ReadFile(keyPath); err == nil {
		if err := os.Chmod(keyPath, 0o600); err != nil {
			return "", err
		}
		return string(key), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	key := crypt.GenerateKey(crypt.AES256CBC)
	file, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		key, err := os.ReadFile(keyPath)
		return string(key), err
	}
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(key); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return key, nil
}

// sqliteDatabasePath mirrors the sqlite driver's URL splitting for the file
// paths zatudan passes as sqlite:<path>. Query parameters are session/driver
// options, not part of the filename.
func sqliteDatabasePath(databaseURL string) string {
	if !strings.HasPrefix(databaseURL, "sqlite:") {
		return ""
	}
	rest := strings.TrimPrefix(databaseURL[len("sqlite:"):], "//")
	path, _, _ := strings.Cut(rest, "?")
	return path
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
	// APP_KEY remains the operator-controlled override. zatudan normally
	// supplies a generated per-database key through Dependencies.AppKey so
	// encrypted cookies survive restarts without requiring a .env file.
	cfg.App.Key = os.Getenv("APP_KEY")
	if cfg.App.Key == "" {
		cfg.App.Key = deps.AppKey
	}
	if cfg.App.Key == "" {
		cfg.App.Key = crypt.GenerateKey(cfg.App.Cipher)
	}
	cfg.Session.Cookie = "zatudan_laravel_session"
	cfg.Session.Lifetime = 30 * 24 * time.Hour
	cfg.Session.ExpireOnClose = true
	// Laravel's session owns CSRF/flash form state and browser login identity.
	// With a database connection it uses laravel_sessions so encrypted cookies
	// carry only the session id and large flashed markdown bodies do not depend
	// on cookie size or process memory.
	// Without one (storybook fixtures and small tests) memory remains enough.
	cfg.Session.Driver = "memory"
	if deps.DatabaseURL != "" {
		cfg.Database.URL = deps.DatabaseURL
		cfg.Session.Driver = "database"
		cfg.Session.Table = "laravel_sessions"
	}

	compat := compatibility.New(deps.Store, deps.Legacy)

	options := laravel.Options{
		Config:    cfg,
		Configure: deps.Configure,
		DB:        deps.Database,
		Logger:    deps.Logger,
		Errors: lweb.Errors{
			Render: apperror.Render(),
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
			m.Web.Append(laravelauth.Session[models.User]{Username: "name"})
			m.Web.Append(authbridge.LegacySession{Store: deps.Store})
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
	if deps.DatabaseURL != "" {
		options.Drivers = []db.Driver{sqlite.Driver}
		options.Migrations = migrations.All
	}
	return options
}
