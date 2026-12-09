package laravelapp

import (
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
)

func TestFileAnchorEncodingIsCollisionFree(t *testing.T) {
	left := fileAnchor("docs-api.md")
	right := fileAnchor("docs/api.md")
	if left == right {
		t.Fatalf("fileAnchor collision: %q", left)
	}
	if got, want := fileAnchor("a.txt"), "f-a-2etxt"; got != want {
		t.Fatalf("fileAnchor(a.txt) = %q, want %q", got, want)
	}
	if got, want := fileAnchor("space.txt "), "f-space-2etxt-20"; got != want {
		t.Fatalf("fileAnchor(space.txt ) = %q, want %q", got, want)
	}
}

func TestSplitUnifiedDiffsUsesChangedFileOrder(t *testing.T) {
	changes := []gitrepo.FileChange{
		{Status: "M", OldPath: "dir/a file.txt", NewPath: "dir/a file.txt"},
		{Status: "A", OldPath: "b.txt", NewPath: "b.txt"},
	}
	patch := "diff --git a/dir/a file.txt b/dir/a file.txt\n" +
		"--- a/dir/a file.txt\n+++ b/dir/a file.txt\n@@ -1 +1 @@\n-one\n+two\n" +
		"diff --git a/b.txt b/b.txt\n" +
		"--- /dev/null\n+++ b/b.txt\n@@ -0,0 +1 @@\n+x\n"
	got := splitUnifiedDiffs(patch, changes)
	if !strings.Contains(got["dir/a file.txt"], "+two") || strings.Contains(got["dir/a file.txt"], "+x") {
		t.Fatalf("first file split wrong: %q", got["dir/a file.txt"])
	}
	if !strings.Contains(got["b.txt"], "+x") || strings.Contains(got["b.txt"], "+two") {
		t.Fatalf("second file split wrong: %q", got["b.txt"])
	}
}
