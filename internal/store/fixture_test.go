//declscope:shared

package store

import (
	"context"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func mustOpen(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open %q: %v", path, err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// mustCategory inserts a discussion category and returns its ID.
func mustCategory(t *testing.T, s *Store, name, slug, format string) int64 {
	t.Helper()
	res, err := s.db.Exec(
		"INSERT INTO discussion_categories(name, slug, description, format) VALUES(?, ?, '', ?)",
		name, slug, format)
	if err != nil {
		t.Fatalf("insert category: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("category id: %v", err)
	}
	return id
}

// mustDiscussion creates a discussion and returns its ID.
func mustDiscussion(t *testing.T, s *Store, categoryID int64, title string) int64 {
	t.Helper()
	id, err := s.CreateDiscussion(context.Background(), 1,
		DiscussionInput{Title: title, Body: "body", CategoryID: categoryID}, 0)
	if err != nil {
		t.Fatalf("CreateDiscussion: %v", err)
	}
	return id
}

func mustListDThreads(t *testing.T, s *Store, discussionID int64) []*DiscussionThread {
	t.Helper()
	ts, err := s.ListDiscussionThreads(context.Background(), discussionID)
	if err != nil {
		t.Fatalf("ListDiscussionThreads: %v", err)
	}
	return ts
}

// mustLabel inserts a workspace-1 issue label; master labels of the same
// name coexist per the union semantics.
func mustLabel(t *testing.T, s *Store, name, color string) int64 {
	t.Helper()
	res, err := s.db.Exec("INSERT INTO labels(workspace_id, kind, name, color) VALUES(1, 'issue', ?, ?)", name, color)
	if err != nil {
		t.Fatalf("insert label: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	return id
}

// backdate moves created_at/updated_at of an issue age into the past.
func backdate(t *testing.T, s *Store, id int64, age time.Duration) {
	t.Helper()
	ts := time.Now().UTC().Add(-age).Unix()
	if _, err := s.db.Exec("UPDATE issues SET created_at = ?, updated_at = ? WHERE id = ?", ts, ts, id); err != nil {
		t.Fatalf("backdate: %v", err)
	}
}

func issueIDs(issues []*Issue) []int64 {
	out := make([]int64, len(issues))
	for i, is := range issues {
		out[i] = is.ID
	}
	return out
}

func equalIDs(got []int64, want ...int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func prInput() PRInput {
	return PRInput{
		BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat",
		BaseSHA: "aaa", HeadSHA: "bbb", Title: "test pr", Body: "body",
	}
}
