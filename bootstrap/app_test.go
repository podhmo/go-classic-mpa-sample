package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestOptionsBuildsStaticBaselineApp(t *testing.T) {
	options := Options()
	if options.Routes.Web == nil {
		t.Fatal("Options missing web routes")
	}
	if options.Views == nil {
		t.Fatal("Options missing views")
	}
	if options.Services == nil {
		t.Fatal("Options missing services factory")
	}
	if len(options.Drivers) != 1 {
		t.Fatalf("drivers = %d, want sqlite driver", len(options.Drivers))
	}
	if len(options.Migrations) != len(migrations.All) {
		t.Fatalf("migrations = %d, want %d", len(options.Migrations), len(migrations.All))
	}
	if len(options.Seeders) != 2 {
		t.Fatalf("seeders = %d, want master/demo", len(options.Seeders))
	}
	if options.Config != nil {
		t.Fatal("Options should leave Config nil so Laravel/laraveltest environment overrides apply")
	}

	app, err := laravel.New(options)
	if err != nil {
		t.Fatalf("laravel.New(Options()): %v", err)
	}
	cfg := config.From(app.Context(context.Background()))
	if cfg.Session.Driver != "memory" {
		t.Fatalf("baseline session driver = %q, want memory without an injected database", cfg.Session.Driver)
	}
	if cfg.App.Env != config.Local {
		t.Fatalf("baseline app env = %q, want local", cfg.App.Env)
	}
	if err := app.Close(); err != nil {
		t.Fatalf("app.Close: %v", err)
	}
}

func TestOptionsLetsEnvironmentOverrideAppEnv(t *testing.T) {
	options := Options()
	options.Env = config.NewEnv(map[string]string{"APP_ENV": string(config.Testing)})
	app, err := laravel.New(options)
	if err != nil {
		t.Fatalf("laravel.New(Options()): %v", err)
	}
	cfg := config.From(app.Context(context.Background()))
	if cfg.App.Env != config.Testing {
		t.Fatalf("app env = %q, want testing", cfg.App.Env)
	}
	if err := app.Close(); err != nil {
		t.Fatalf("app.Close: %v", err)
	}
}

func TestPersistentAppKeySurvivesReloads(t *testing.T) {
	t.Setenv("APP_KEY", "")
	dbPath := filepath.Join(t.TempDir(), "app.db")
	first, err := persistentAppKey("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("first key: %v", err)
	}
	second, err := persistentAppKey("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if first == "" || first != second {
		t.Fatalf("keys differ: first=%q second=%q", first, second)
	}
	info, err := os.Stat(dbPath + ".key")
	if err != nil {
		t.Fatalf("key file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %o, want 600", info.Mode().Perm())
	}
}

func TestPersistentAppKeyUsesEnvironmentOverride(t *testing.T) {
	t.Setenv("APP_KEY", "base64:test-override")
	key, err := persistentAppKey("sqlite::memory:")
	if err != nil {
		t.Fatal(err)
	}
	if key != "base64:test-override" {
		t.Fatalf("key = %q, want APP_KEY override", key)
	}
	if !strings.HasPrefix(key, "base64:") {
		t.Fatalf("key = %q, want base64 prefix", key)
	}
}

func TestOpenDatabaseMigratesDomainSchemaThroughLaravelBaseline(t *testing.T) {
	database, err := OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	defer database.Close()

	ctx := database.DB.Context(context.Background())
	tables, err := db.Select[string](ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('workspaces', 'issues', 'pull_requests') ORDER BY name")
	if err != nil {
		t.Fatalf("inspect tables: %v", err)
	}
	if len(tables) != 3 {
		t.Fatalf("domain tables = %v, want workspaces/issues/pull_requests", tables)
	}
	baseline, err := db.Table("migrations").Where("migration", "=", "2026_12_08_000000_apply_legacy_schema_baseline").Count(ctx)
	if err != nil {
		t.Fatalf("count baseline migration: %v", err)
	}
	if baseline != 1 {
		t.Fatalf("baseline migration rows = %d, want 1", baseline)
	}
}

func TestOpenDatabaseRecordsBaselineOnLegacyStoreDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	legacy, err := store.Open(path)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("legacy.Close: %v", err)
	}

	database, err := OpenDatabase("sqlite:" + path)
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	defer database.Close()
	ctx := database.DB.Context(context.Background())
	baseline, err := db.Table("migrations").Where("migration", "=", "2026_12_08_000000_apply_legacy_schema_baseline").Count(ctx)
	if err != nil {
		t.Fatalf("count baseline migration: %v", err)
	}
	if baseline != 1 {
		t.Fatalf("baseline migration rows = %d, want 1", baseline)
	}
}

func TestProductionMigrationDropsLegacySessionsButClassicStoreCanRecreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	database, err := OpenDatabase("sqlite:" + path)
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	if err := PrepareDatabase(database); err != nil {
		_ = database.Close()
		t.Fatalf("PrepareDatabase: %v", err)
	}

	ctx := database.DB.Context(context.Background())
	tables, err := db.Select[string](ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('sessions', 'laravel_sessions') ORDER BY name")
	if err != nil {
		t.Fatalf("inspect session tables: %v", err)
	}
	if got, want := strings.Join(tables, ","), "laravel_sessions"; got != want {
		t.Fatalf("session tables = %q, want %q", got, want)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("database.Close: %v", err)
	}

	legacy, err := store.Open(path)
	if err != nil {
		t.Fatalf("store.Open after production migration: %v", err)
	}
	defer legacy.Close()
	legacyTables, _, err := legacy.SchemaObjects(context.Background())
	if err != nil {
		t.Fatalf("SchemaObjects: %v", err)
	}
	if !strings.Contains(","+strings.Join(legacyTables, ",")+",", ",sessions,") {
		t.Fatalf("classic store did not recreate sessions table: %v", legacyTables)
	}
}

func TestServerLeavesAPIUnmountedWithoutCredentials(t *testing.T) {
	database, err := OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	server, err := NewServer(ServerDependencies{Database: database})
	if err != nil {
		_ = database.Close()
		t.Fatalf("NewServer: %v", err)
	}
	defer server.App.Close()

	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil))
	res := recorder.Result()
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unmounted API status = %d, want 404", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		t.Fatalf("unmounted API Content-Type = %q, want browser fallback rather than JSON API", ct)
	}
}
