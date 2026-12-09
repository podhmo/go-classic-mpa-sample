package actions

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

func openChangesTestDatabase(t *testing.T) (*db.DB, context.Context) {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := (db.Migrator{DB: database, Migrations: migrations.SchemaBaseline}).Migrate(context.Background()); err != nil {
		database.Close()
		t.Fatalf("migrate schema baseline: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return database, database.Context(context.Background())
}

func TestChangeActionsListLatestAndPurge(t *testing.T) {
	_, ctx := openChangesTestDatabase(t)

	if err := RecordChange(ctx, events.Change{Topic: events.IssuesTopic, Kind: events.KindNew, Target: 1}); err != nil {
		t.Fatalf("RecordChange first: %v", err)
	}
	first, err := LatestChangeSeq(ctx)
	if err != nil {
		t.Fatalf("LatestChangeSeq first: %v", err)
	}
	if err := RecordChange(ctx, events.Change{Topic: events.IssueTopic(1), Kind: events.KindComment, Target: 2, Parent: 3}); err != nil {
		t.Fatalf("RecordChange second: %v", err)
	}

	changes, err := ListChanges(ctx, first)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("len(changes) = %d, want 1: %+v", len(changes), changes)
	}
	if got := changes[0]; got.Topic != events.IssueTopic(1) || got.Kind != events.KindComment || got.Target != 2 || got.Parent != 3 || got.Seq <= first {
		t.Fatalf("change = %+v, first seq %d", got, first)
	}

	if err := PurgeChanges(ctx, time.Now().UTC().Add(time.Second)); err != nil {
		t.Fatalf("PurgeChanges: %v", err)
	}
	changes, err = ListChanges(ctx, 0)
	if err != nil {
		t.Fatalf("ListChanges after purge: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("len(changes) after purge = %d, want 0", len(changes))
	}
}

func TestWatchChangesPublishesCommittedRows(t *testing.T) {
	database, base := openChangesTestDatabase(t)
	ctx, cancel := context.WithCancel(base)
	defer cancel()

	got := make(chan events.Change, 1)
	go watchChanges(ctx, time.Millisecond, 0, func(change events.Change) {
		got <- change
	})

	if err := RecordChange(database.Context(context.Background()), events.Change{Topic: events.PullsTopic, Kind: events.KindStatus, Target: 7}); err != nil {
		t.Fatalf("RecordChange: %v", err)
	}
	select {
	case change := <-got:
		if change.Topic != events.PullsTopic || change.Kind != events.KindStatus || change.Target != 7 {
			t.Fatalf("watched change = %+v", change)
		}
	case <-time.After(time.Second):
		t.Fatal("watchChanges did not publish the committed row")
	}
}
