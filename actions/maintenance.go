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
	list := func(where string) ([]string, error) {
		rows, err := db.From(ctx).Pool().QueryContext(ctx,
			"SELECT name FROM sqlite_master WHERE "+where+" ORDER BY name")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, name)
		}
		return out, rows.Err()
	}

	tables, err = list("type='table' AND name NOT LIKE 'sqlite_stat%'")
	if err != nil {
		return nil, nil, fmt.Errorf("actions: list tables: %w", err)
	}
	indexes, err = list("type='index' AND name NOT LIKE 'sqlite_autoindex%'")
	if err != nil {
		return nil, nil, fmt.Errorf("actions: list indexes: %w", err)
	}
	return tables, indexes, nil
}
