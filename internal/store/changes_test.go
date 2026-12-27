//declscope:namespace change

package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// The changes table is the live-updates channel: every committed mutation
// must land there with the right topic/kind/target so open pages — served
// by any process watching the file — can refetch.
func TestCommitTxRecordsChange(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateIssue(ctx, 1, IssueInput{Title: "n"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	cid, err := s.CreateComment(ctx, id, "hello", 0)
	if err != nil {
		t.Fatal(err)
	}

	changes, err := s.ListChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 {
		t.Fatalf("want 3 changes, got %d: %+v", len(changes), changes)
	}
	if c := changes[0]; c.Topic != events.IssuesTopic || c.Kind != events.KindNew || c.Target != id {
		t.Fatalf("got %+v", c)
	}
	if c := changes[1]; c.Topic != events.WorkspacesTopic || c.Kind != events.KindEdit || c.Target != 1 {
		t.Fatalf("workspace count invalidation = %+v", c)
	}
	if c := changes[2]; c.Topic != events.IssueTopic(id) || c.Kind != events.KindComment || c.Target != cid {
		t.Fatalf("got %+v", c)
	}
}

// Seq is the cross-process ordering of commits: ListChanges returns rows
// strictly after the given position, in order.
func TestListChangesOrdersAfterSeq(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateIssue(ctx, 1, IssueInput{Title: "n"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetIssueStatus(ctx, id, StatusClosed); err != nil {
		t.Fatal(err)
	}
	last, err := s.LatestChangeSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateIssue(ctx, id, IssueInput{Title: "m"}); err != nil {
		t.Fatal(err)
	}

	changes, err := s.ListChanges(ctx, last)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("want detail and list edits, got %+v", changes)
	}
	for _, c := range changes {
		if c.Kind != events.KindEdit {
			t.Fatalf("want only edits, got %+v", changes)
		}
		if c.Seq <= last {
			t.Fatalf("seq %d not after %d", c.Seq, last)
		}
	}
	if changes[0].Topic != events.IssueTopic(id) || changes[1].Topic != events.IssuesTopic {
		t.Fatalf("edit topics = %+v", changes)
	}
}

// SetThreadAnswer reports the previously marked thread in Parent so the
// client can re-render both <li>s.
func TestAnswerChangeReportsPreviousMark(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	qa := mustCategory(t, s, "Q&A", "qa", CategoryFormatQA)
	did, err := s.CreateDiscussion(ctx, 1, DiscussionInput{Title: "d", CategoryID: qa}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t1, err := s.CreateDiscussionThread(ctx, did, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	t2, err := s.CreateDiscussionThread(ctx, did, "b", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetThreadAnswer(ctx, did, t1, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetThreadAnswer(ctx, did, t2, true); err != nil {
		t.Fatal(err)
	}

	changes, err := s.ListChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var answer *events.Change
	for i := range changes {
		if changes[i].Kind == events.KindAnswer {
			c := changes[i]
			answer = &c
		}
	}
	if answer == nil || answer.Topic != events.DiscussionTopic(did) ||
		answer.Target != t2 || answer.Parent != t1 {
		t.Fatalf("answer change = %+v in %+v, want answer target=%d parent=%d", answer, changes, t2, t1)
	}
}

// A rolled-back mutation must leave no hint behind — hints and mutations
// commit or vanish together.
func TestFailedMutationRecordsNoChange(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.CreateComment(ctx, 999, "nope", 0); err == nil {
		t.Fatal("want ErrNotFound")
	}
	changes, err := s.ListChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("want no changes, got %+v", changes)
	}
}

// A database stamped user_version=1 before the changes table existed
// never re-runs migrateV1, so migrateV2 must add it — otherwise every
// commitTx insert fails and all writes roll back.
func TestMigrateV1DatabaseGainsChangesTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zatudan.db")
	s := mustOpen(t, path)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Rewind the file to its pre-changes state: no table, version 1.
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE changes"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s = mustOpen(t, path)
	if _, err := s.CreateIssue(context.Background(), 1, IssueInput{Title: "n"}, 0); err != nil {
		t.Fatalf("write on migrated v1 database: %v", err)
	}
}

// Two Store handles on the same file are the CLI↔server split in
// miniature: a write through one handle must surface through the other's
// watcher. This is the path that makes `issues --db` live-update pages.
func TestWatchChangesAcrossStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zatudan.db")
	server := mustOpen(t, path)
	cli := mustOpen(t, path)
	ctx := t.Context()

	after, err := server.LatestChangeSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan events.Change, 8)
	go server.watchChanges(ctx, 10*time.Millisecond, after, func(c events.Change) { got <- c })

	id, err := cli.CreateIssue(ctx, 1, IssueInput{Title: "from cli"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	cid, err := cli.CreateComment(ctx, id, "hello from cli", 0)
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.After(3 * time.Second)
	seenNew, seenComment := false, false
	for !seenNew || !seenComment {
		select {
		case c := <-got:
			if c.Kind == events.KindNew && c.Topic == events.IssuesTopic && c.Target == id {
				seenNew = true
			}
			if c.Kind == events.KindComment {
				if c.Target != cid {
					t.Fatalf("got %+v", c)
				}
				seenComment = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for cli changes; new=%v comment=%v", seenNew, seenComment)
		}
	}
}

// A watcher that starts after writes happened begins at the high-water
// mark — backlog is skipped, not replayed.
func TestWatchChangesSkipsBacklog(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()

	if _, err := s.CreateIssue(ctx, 1, IssueInput{Title: "old"}, 0); err != nil {
		t.Fatal(err)
	}

	after, err := s.LatestChangeSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan events.Change, 8)
	go s.watchChanges(ctx, 10*time.Millisecond, after, func(c events.Change) { got <- c })

	select {
	case c := <-got:
		t.Fatalf("backlog was replayed: %+v", c)
	case <-time.After(100 * time.Millisecond):
	}
}

// Issue status changes appear both on the detail topic and the list topic:
// the list renders status badges and open/closed tabs, so a detail-only hint
// would leave migrated list rows stale.
func TestIssueStatusRecordsListChange(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateIssue(ctx, 1, IssueInput{Title: "n"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	last, err := s.LatestChangeSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetIssueStatus(ctx, id, StatusClosed); err != nil {
		t.Fatal(err)
	}

	changes, err := s.ListChanges(ctx, last)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range changes {
		if c.Kind == events.KindStatus && c.Target == id {
			seen[c.Topic] = true
		}
	}
	if !seen[events.IssueTopic(id)] || !seen[events.IssuesTopic] {
		t.Fatalf("status changes = %+v, want detail and list topics", changes)
	}
}
