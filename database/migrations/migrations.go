// Package migrations lists zatudan's Laravel-managed schema migrations.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"

	"github.com/podhmo/go-classic-mpa-sample/database/legacyschema"
)

// SchemaBaseline is the part OpenDatabase must apply before legacy store or
// seed/master-data code can use the pool. Framework tables whose DDL depends
// on application config stay in All and run after laravel.New binds that
// config into context.
var SchemaBaseline = []db.Migration{
	// The domain schema still has legacy user_version migrations. Run them as
	// one no-transaction baseline so production bootstrap is ordered and
	// recorded by Laravel migrations; new changes can then be ordinary
	// forward-only Laravel migrations instead of extending the legacy list.
	{Name: "2026_12_08_000000_apply_legacy_schema_baseline", NoTransaction: true, Run: applyLegacySchemaBaseline},
}

var All = []db.Migration{
	SchemaBaseline[0],
	{Name: "2026_12_09_000000_create_laravel_sessions_table", Run: session.CreateTable},
	// Browser authentication is Laravel-owned. The legacy sessions table
	// remains creatable through store.Open/FromDB for the classic comparison
	// corpus, but production drops it after the compatibility baseline.
	{Name: "2026_12_09_000100_drop_legacy_sessions_table", Run: dropLegacySessionsTable},
}

func applyLegacySchemaBaseline(ctx context.Context) error {
	return legacyschema.Migrate(ctx, db.From(ctx).Pool())
}

func dropLegacySessionsTable(ctx context.Context) error {
	return schema.DropIfExists(ctx, "sessions")
}
