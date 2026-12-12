package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCauseToChangesTable(ctx context.Context) error {
	return schema.Alter(ctx, "changes", func(table *schema.Blueprint) {
		table.String("cause").Length(128).Nullable()
	})
}
