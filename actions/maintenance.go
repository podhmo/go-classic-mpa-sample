package actions

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// AnalyzeDatabase updates SQLite query planner statistics for the application
// database carried by ctx.
func AnalyzeDatabase(ctx context.Context) error {
	if _, err := db.From(ctx).Pool().ExecContext(ctx, "ANALYZE"); err != nil {
		return fmt.Errorf("actions: analyze database: %w", err)
	}
	return nil
}

// SchemaObjects lists the database's tables and named indexes as recorded in
// sqlite_master, each sorted by name. Internal bookkeeping objects are
// filtered so the result reflects the declared application schema.
func SchemaObjects(ctx context.Context) (tables, indexes []string, err error) {
	list := func(objectType, excludedPattern string) ([]string, error) {
		return db.Table("sqlite_master").
			Where("type", "=", objectType).
			WhereNotLike("name", excludedPattern, false).
			OrderBy("name").
			Pluck[string](ctx, "name")
	}

	tables, err = list("table", "sqlite_stat%")
	if err != nil {
		return nil, nil, fmt.Errorf("actions: list tables: %w", err)
	}
	indexes, err = list("index", "sqlite_autoindex%")
	if err != nil {
		return nil, nil, fmt.Errorf("actions: list indexes: %w", err)
	}
	return tables, indexes, nil
}
