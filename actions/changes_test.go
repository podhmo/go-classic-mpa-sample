package actions

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
)

func openChangesTestDatabase(t *testing.T) (*db.DB, context.Context) {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := (db.Migrator{DB: database, Migrations: migrations.All}).Migrate(context.Background()); err != nil {
		database.Close()
		t.Fatalf("migrate schema: %v", err)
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

	empty, err := LatestChangeSeq(ctx)
	if err != nil || empty != 0 {
		t.Fatalf("LatestChangeSeq empty = %d, %v; want 0, nil", empty, err)
	}
	if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssuesTopic, Kind: liveupdates.KindNew, Target: 1}); err != nil {
		t.Fatalf("RecordChange first: %v", err)
	}
	first, err := LatestChangeSeq(ctx)
	if err != nil {
		t.Fatalf("LatestChangeSeq first: %v", err)
	}
	if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.IssueTopic(1), Kind: liveupdates.KindComment, Target: 2, Parent: 3, Cause: "test-cause"}); err != nil {
		t.Fatalf("RecordChange second: %v", err)
	}

	changes, err := ListChanges(ctx, first)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("len(changes) = %d, want 1: %+v", len(changes), changes)
	}
	if got := changes[0]; got.Topic != liveupdates.IssueTopic(1) || got.Kind != liveupdates.KindComment || got.Target != 2 || got.Parent != 3 || got.Cause != "test-cause" || got.Seq <= first {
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

	got := make(chan liveupdates.Change, 1)
	go watchChanges(ctx, time.Millisecond, 0, func(change liveupdates.Change) {
		got <- change
	})

	if err := RecordChange(database.Context(context.Background()), liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: 7}); err != nil {
		t.Fatalf("RecordChange: %v", err)
	}
	select {
	case change := <-got:
		if change.Topic != liveupdates.PullsTopic || change.Kind != liveupdates.KindStatus || change.Target != 7 {
			t.Fatalf("watched change = %+v", change)
		}
	case <-time.After(time.Second):
		t.Fatal("watchChanges did not publish the committed row")
	}
}
