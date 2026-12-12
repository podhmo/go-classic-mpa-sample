// Package migrations lists zatudan's Laravel-managed schema migrations.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/podhmo/go-classic-mpa-sample/database/legacyschema"
)

// SchemaBaseline is the part OpenDatabase must apply before legacy store or
// seed/master-data code can use the pool. All later migrations are explicit
// about their table names so operational preparation can run them without
// constructing an application only to bind config into context.
var SchemaBaseline = []db.Migration{
	// The domain schema still has legacy user_version migrations. Run them as
	// one no-transaction baseline so production bootstrap is ordered and
	// recorded by Laravel migrations; new changes can then be ordinary
	// forward-only Laravel migrations instead of extending the legacy list.
	{Name: "2026_12_08_000000_apply_legacy_schema_baseline", NoTransaction: true, Run: applyLegacySchemaBaseline},
}

var All = []db.Migration{
	SchemaBaseline[0],
	{Name: "2026_12_09_000000_create_laravel_sessions_table", Run: createLaravelSessionsTable},
	// Browser authentication is Laravel-owned. The legacy sessions table
	// remains creatable through store.Open/FromDB for the classic comparison
	// corpus, but production drops it after the compatibility baseline.
	{Name: "2026_12_09_000100_drop_legacy_sessions_table", Run: dropLegacySessionsTable},
	{Name: "2026_12_12_000000_add_cause_to_changes_table", Run: addCauseToChangesTable},
}

func applyLegacySchemaBaseline(ctx context.Context) error {
	return legacyschema.Migrate(ctx, db.From(ctx).Pool())
}

func createLaravelSessionsTable(ctx context.Context) error {
	return schema.Create(ctx, "laravel_sessions", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.BigInteger("user_id").Nullable().Index()
		table.String("ip_address").Length(45).Nullable()
		table.Text("user_agent").Nullable()
		table.LongText("payload")
		table.Timestamp("last_activity").Index()
	})
}

func dropLegacySessionsTable(ctx context.Context) error {
	return schema.DropIfExists(ctx, "sessions")
}
