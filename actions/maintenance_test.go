package actions

import (
	"slices"
	"strings"
	"testing"
)

func TestSchemaObjectsFiltersSQLiteBookkeeping(t *testing.T) {
	_, ctx := openChangesTestDatabase(t)
	if err := AnalyzeDatabase(ctx); err != nil {
		t.Fatalf("AnalyzeDatabase: %v", err)
	}
	tables, indexes, err := SchemaObjects(ctx)
	if err != nil {
		t.Fatalf("SchemaObjects: %v", err)
	}
	if !slices.Contains(tables, "issues") {
		t.Errorf("tables missing issues: %v", tables)
	}
	for _, name := range tables {
		if strings.HasPrefix(name, "sqlite_stat") {
			t.Errorf("statistics table %q leaked into tables: %v", name, tables)
		}
	}
	if !slices.IsSorted(tables) || !slices.IsSorted(indexes) {
		t.Errorf("SchemaObjects output not sorted: tables=%v indexes=%v", tables, indexes)
	}
	for _, name := range indexes {
		if strings.HasPrefix(name, "sqlite_autoindex") {
			t.Errorf("internal index %q leaked into indexes: %v", name, indexes)
		}
	}
}
