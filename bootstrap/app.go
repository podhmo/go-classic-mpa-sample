// Package bootstrap wires the Laravel application for zatudan.
package bootstrap

import (
	"context"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	laravel "go.laravel.com"
	laravelauth "go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	lmiddleware "go.laravel.com/middleware"
	"go.laravel.com/routing"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/routes"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/viewfuncs"
)

// startupDependencies are the production runtime inputs bootstrap wires into
// the Laravel application. Test/comparison fallback handlers stay outside this
// struct and enter only through the comparison constructor boundary.
type startupDependencies struct {
	Repo     gitrepo.PullOperations
	Database *Database
	API      http.Handler
}

type constructorOverrides struct {
	logger    *slog.Logger
	appKey    string
	configure func(*config.Config, *config.Env)
}

// Database is the application's SQLite handle. OpenDatabase applies the frozen
// domain baseline before the Laravel app runs config-dependent migrations.
type Database struct {
	URL string
	DB  *db.DB
}

// OpenDatabase opens the application database through Laravel's sqlite driver.
// The caller owns Close until the database is passed successfully to an app
// constructor; after that the Laravel app owns the pool.
func OpenDatabase(databaseURL string) (*Database, error) {
	ldb, err := db.Open(db.Config{URL: databaseURL}, sqlite.Driver)
	if err != nil {
		return nil, err
	}
	if _, err := (db.Migrator{DB: ldb, Migrations: migrations.SchemaBaseline}).Migrate(context.Background()); err != nil {
		_ = ldb.Close()
		return nil, err
	}
	return &Database{URL: databaseURL, DB: ldb}, nil
}

// Close closes the shared database pool when it has not been handed to an app.
func (d *Database) Close() error {
	return d.DB.Close()
}

// PrepareDatabase applies the operational database preparation normally owned
// by application startup: the per-database encryption key exists and all
// Laravel-owned migrations have run. Unlike app construction, the caller keeps
// database pool ownership.
func PrepareDatabase(database *Database) error {
	if _, err := persistentAppKey(database.URL); err != nil {
		return err
	}
	return migrateDatabase(context.Background(), database.DB)
}

func migrateDatabase(ctx context.Context, handle *db.DB) error {
	_, err := (db.Migrator{DB: handle, Migrations: migrations.All}).Migrate(ctx)
	return err
}

// Options returns zatudan's static Laravel application wiring in the upstream
// skeleton shape. It is the test/comparison baseline: production startup inputs
// that cannot be derived from framework env alone (the shared SQLite pool,
// pull repository, and conditional API adapter) remain in NewServer.
func Options() laravel.Options {
	return options(startupDependencies{}, constructorOverrides{}, routes.Web)
}

// NewComparison builds an app around a caller-supplied comparison fallback.
// Production composition uses NewServer instead.
func NewComparison(legacy http.Handler, repo gitrepo.PullOperations) (*laravel.App, error) {
	return newWithConfigure(legacy, repo, nil, nil, nil)
}

// NewComparisonWithDatabase is NewComparison with Laravel's database connection
// set to the shared application pool opened by OpenDatabase. A successful call
// transfers database pool ownership to the returned app; close the app rather
// than the database.
func NewComparisonWithDatabase(legacy http.Handler, repo gitrepo.PullOperations, database *Database) (*laravel.App, error) {
	return newWithConfigure(legacy, repo, database, nil, nil)
}

// NewStorybook builds the UI fixture application. Its unmatched routes stay
// plain 404s because fixture stories exercise registered application routes,
// not the comparison fallback corpus.
func NewStorybook(repo gitrepo.PullOperations, database *Database) (*laravel.App, error) {
	return newStorybook(repo, database, "")
}

// NewStorybookWithBasePath is the test override used when views were copied to
// a temporary directory. Normal storybook construction infers the repository
// root internally.
func NewStorybookWithBasePath(repo gitrepo.PullOperations, database *Database, basePath string) (*laravel.App, error) {
	return newStorybook(repo, database, basePath)
}

func newStorybook(repo gitrepo.PullOperations, database *Database, basePath string) (*laravel.App, error) {
	if basePath == "" {
		inferred, err := storybookBasePath()
		if err != nil {
			return nil, err
		}
		basePath = inferred
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return newWithConfigure(http.NotFoundHandler(), repo, database, logger, func(cfg *config.Config, _ *config.Env) {
		cfg.App.Debug = true
		cfg.App.BasePath = basePath
	})
}

func storybookBasePath() (string, error) {
	var candidates []string
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Join(filepath.Dir(file), ".."))
	}
	if wd, err := os.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			candidates = append(candidates, dir)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	for _, candidate := range candidates {
		basePath, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if info, err := os.Stat(filepath.Join(basePath, "resources", "views")); err == nil && info.IsDir() {
			return basePath, nil
		}
	}
	return "", errors.New("storybook: cannot locate resources/views")
}

func newWithConfigure(legacy http.Handler, repo gitrepo.PullOperations, database *Database, logger *slog.Logger, configure func(*config.Config, *config.Env)) (*laravel.App, error) {
	return newWithRoutes(startupDependencies{
		Repo:     repo,
		Database: database,
	}, constructorOverrides{
		logger:    logger,
		configure: configure,
	}, routes.WebWithFallback(legacy))
}

func newWithStartupDependencies(deps startupDependencies, overrides constructorOverrides) (*laravel.App, error) {
	return newWithRoutes(deps, overrides, routes.Web)
}

func newWithRoutes(deps startupDependencies, overrides constructorOverrides, webRoutes func(*routing.Router, *config.Config)) (*laravel.App, error) {
	if concrete, ok := deps.Repo.(*gitrepo.Repo); ok && concrete == nil {
		deps.Repo = nil
	}
	if deps.Database != nil {
		key, err := persistentAppKey(deps.Database.URL)
		if err != nil {
			return nil, err
		}
		overrides.appKey = key
	}
	app, err := laravel.New(options(deps, overrides, webRoutes))
	if err != nil {
		return nil, err
	}
	if deps.Database == nil {
		return app, nil
	}
	// zatudan's operational contract is store.Open-style automatic migration,
	// not a separate deploy command. Laravel-owned tables therefore migrate at
	// startup too, while remaining ordinary forward-only Laravel migrations.
	ctx := app.Context(context.Background())
	if err := migrateDatabase(ctx, db.From(ctx)); err != nil {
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

func configureZatudan(cfg *config.Config, env *config.Env, deps startupDependencies, overrides constructorOverrides) {
	cfg.App.Name = "Zatudan"
	// zatudan is a self-hosted local server and already accepts loopback or
	// operator-chosen bind addresses, so production host pinning cannot know
	// the deployment host here. Keep the no-env default local, while explicit
	// APP_ENV values (including laraveltest's testing override) still win.
	if env.String("APP_ENV", "") == "" {
		cfg.App.Env = config.Local
	}
	// APP_KEY remains the operator-controlled override. zatudan normally
	// supplies a generated per-database key from bootstrap.Database so
	// encrypted cookies survive restarts without requiring a .env file.
	if cfg.App.Key == "" {
		cfg.App.Key = overrides.appKey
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
	// on cookie size or process memory. Without one memory remains enough.
	if deps.Database != nil {
		cfg.Database.URL = deps.Database.URL
	}
	if deps.Database != nil || cfg.Database.URL != "" {
		cfg.Session.Driver = "database"
		cfg.Session.Table = "laravel_sessions"
	} else {
		cfg.Session.Driver = "memory"
	}
	if overrides.configure != nil {
		overrides.configure(cfg, env)
	}
}

// options assembles Laravel's application options. Static application wiring
// lives here; constructor-specific concerns such as storybook logging and
// generated app keys arrive through constructorOverrides.
func options(deps startupDependencies, overrides constructorOverrides, webRoutes func(*routing.Router, *config.Config)) laravel.Options {
	var databaseHandle *db.DB
	if deps.Database != nil {
		databaseHandle = deps.Database.DB
	}

	options := laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			configureZatudan(cfg, env, deps, overrides)
		},
		DB:     databaseHandle,
		Logger: overrides.logger,
		Errors: lweb.Errors{
			Render: apperror.Render(),
		},
		Routes: laravel.Routes{
			Web: webRoutes,
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return viewfuncs.New(ctx)
		},
		Users: []laravel.UserProvider{
			laravel.Users[models.User](laravelauth.ModelUsers[models.User]{Username: "name"}),
		},
		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			svc := services.New(env, app)
			svc.Pulls = deps.Repo
			return svc
		}),
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(laravelauth.Session[models.User]{Username: "name"})
			// The legacy application has no method spoofing or browser CORS
			// surface. Laravel's zero-value CORS middleware opens /api/* to
			// every origin, so keeping framework defaults here would change
			// the fallback API's security posture.
			m.Global.Remove(lmiddleware.SecurityHeaders{}, lmiddleware.HandleCORS{}, lmiddleware.SpoofMethods{})
			m.Replace(lmiddleware.EncryptCookies{Except: []string{"lang", "zatudan_draft_posted"}})
			// Diff paths are exact git bytes, not prose input. Trimming a hidden
			// path field can retarget or reject comments on filenames with edge
			// whitespace.
			m.Replace(lmiddleware.TrimStrings{Except: []string{"path"}})
			m.Global.Prepend(lweb.MiddlewareFunc(securityHeaders))
		},
	}
	if deps.API != nil {
		options.Routes.API = routes.API(deps.API)
		options.Routes.APIPrefix = "/api/v1"
	}
	options.Drivers = []db.Driver{sqlite.Driver}
	options.Migrations = migrations.All
	options.Seeders = seeders.All
	return options
}
