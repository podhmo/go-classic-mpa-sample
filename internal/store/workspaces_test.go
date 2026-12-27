//declscope:namespace workspace

package store

import (
	"context"
	"testing"
)

func TestWorkspaceRefBySlugSkipsCounts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.CreateIssue(ctx, 1, IssueInput{Title: "counted"}, 0); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	cat := mustCategory(t, s, "General", "general", CategoryFormatOpen)
	mustDiscussion(t, s, cat, "counted")

	ref, err := s.WorkspaceRefBySlug(ctx, DefaultWorkspaceSlug)
	if err != nil {
		t.Fatalf("WorkspaceRefBySlug: %v", err)
	}
	if ref.ID == 0 || ref.Slug != DefaultWorkspaceSlug {
		t.Fatalf("ref = %+v, want default workspace identity", ref)
	}
	if ref.IssueCount != 0 || ref.DiscussionCount != 0 {
		t.Fatalf("ref counts = %d/%d, want zero-valued lightweight lookup", ref.IssueCount, ref.DiscussionCount)
	}
	full, err := s.WorkspaceBySlug(ctx, DefaultWorkspaceSlug)
	if err != nil {
		t.Fatalf("WorkspaceBySlug: %v", err)
	}
	if full.IssueCount != 1 || full.DiscussionCount != 1 {
		t.Fatalf("full counts = %d/%d, want 1/1", full.IssueCount, full.DiscussionCount)
	}
}

func TestWorkspaceMutationsRecordChanges(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateWorkspace(ctx, WorkspaceInput{Slug: "second"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := s.DeleteWorkspace(ctx, "second"); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	changes, err := s.ListChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("want create/delete workspace changes, got %+v", changes)
	}
	if changes[0].Topic != "workspaces" || changes[0].Kind != "new" || changes[0].Target != id {
		t.Fatalf("create change = %+v", changes[0])
	}
	if changes[1].Topic != "workspaces" || changes[1].Kind != "delete" || changes[1].Target != id {
		t.Fatalf("delete change = %+v", changes[1])
	}
}
