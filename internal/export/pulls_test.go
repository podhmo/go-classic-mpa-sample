package export

import (
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// PullRequestMarkdown: metadata block, commit list, plain comments and
// review comments in the sketch's `path:L<line>` format with an
// unnumbered snippet fence.
func TestPullRequestMarkdown(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	path := "b.txt"
	line := int64(3)
	anchorSHA := "abc"
	snippet := "two\nthree\nfour"
	pr := &models.PullRequest{
		ID: 7, Title: "add b", Body: "body text",
		Status: models.PullStatusOpen, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/x",
		CreatedAt: now, UpdatedAt: now,
		Author: &models.User{Name: "alice"},
	}
	md := PullRequestMarkdown(PRMarkdownData{
		PR: pr,
		Commits: []PRCommit{
			{SHA: "abc1234567890def", Subject: "add b", Author: "alice", Date: now},
		},
		Comments: []*models.PullComment{
			{ID: 1, Body: "lgtm", CreatedAt: now, Author: &models.User{Name: "bob"}},
			{ID: 2, Body: "fix this", Path: &path, Line: &line, Side: "right",
				AnchorSHA: &anchorSHA, DiffSnippet: &snippet, CreatedAt: now,
				Author: &models.User{Name: "carol"}},
		},
	})
	for _, want := range []string{
		"# add b", "**Pull request**: #7", "**Status**: open",
		"### Comment by @bob", "### Review comment on `b.txt:L3`",
		"```\ntwo\nthree\nfour\n```",
		"`abc123456789` add b — alice",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	// No line-number prefixes inside the snippet fence — agents miscount.
	if strings.Contains(md, "3: two") || strings.Contains(md, "3 two") {
		t.Fatalf("snippet must not carry line numbers:\n%s", md)
	}
}

func TestLegacyPullRequestMarkdownBoundary(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	md := LegacyPullRequestMarkdown(&store.PullRequest{
		ID: 8, Title: "legacy", Status: store.PRStatusOpen,
		BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat",
		CreatedAt: now, UpdatedAt: now,
	}, nil, []*store.PRComment{{ID: 1, Body: "plain", CreatedAt: now}})
	for _, want := range []string{"# legacy", "**Pull request**: #8", "### Comment by anonymous"} {
		if !strings.Contains(md, want) {
			t.Fatalf("legacy markdown missing %q:\n%s", want, md)
		}
	}
}
