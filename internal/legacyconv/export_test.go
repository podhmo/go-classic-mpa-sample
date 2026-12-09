package legacyconv

import (
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestIssueMarkdownBoundary(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	md := IssueMarkdown(&store.Issue{
		ID: 3, Title: "legacy", Status: store.StatusOpen,
		CreatedAt: now, UpdatedAt: now,
		Author: &store.User{Name: "alice"},
		Labels: []store.Label{{Name: "bug"}},
	}, []*store.Comment{{ID: 1, Body: "plain", CreatedAt: now}}, "default")
	for _, want := range []string{"# legacy", "**Issue**: #3", "**Author**: @alice", "**Labels**: bug", "### Comment by anonymous"} {
		if !strings.Contains(md, want) {
			t.Fatalf("issue markdown missing %q:\n%s", want, md)
		}
	}
}

func TestDiscussionMarkdownBoundary(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	md := DiscussionMarkdown(&store.Discussion{
		ID: 2, Title: "legacy discussion", Answered: true,
		Category:  store.DiscussionCategory{Name: "Q&A", Format: store.CategoryFormatQA},
		CreatedAt: now, UpdatedAt: now,
	}, []*store.DiscussionThread{{ID: 1, Body: "answer", IsAnswer: true, CreatedAt: now}}, "default")
	for _, want := range []string{"# legacy discussion", "**Answered**: yes", "### Thread by anonymous", "· answer"} {
		if !strings.Contains(md, want) {
			t.Fatalf("discussion markdown missing %q:\n%s", want, md)
		}
	}
}

func TestPullRequestMarkdownBoundary(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	md := PullRequestMarkdown(&store.PullRequest{
		ID: 8, Title: "legacy", Status: store.PRStatusOpen,
		BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat",
		CreatedAt: now, UpdatedAt: now,
	}, nil, []*store.PRComment{{ID: 1, Body: "plain", CreatedAt: now}})
	for _, want := range []string{"# legacy", "**Pull request**: #8", "### Comment by anonymous"} {
		if !strings.Contains(md, want) {
			t.Fatalf("pull markdown missing %q:\n%s", want, md)
		}
	}
}
