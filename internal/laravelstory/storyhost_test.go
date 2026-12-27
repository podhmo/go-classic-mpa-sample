package laravelstory

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The storybook's compiled host boundary must not make Laravel view edits
// a restart-only workflow. NewStorybook points Laravel's debug view loader
// at resources/views on disk, so editing a template changes the next render.
func TestRenderPageReadsViewsFromDisk(t *testing.T) {
	basePath := t.TempDir()
	viewsDir := filepath.Join(basePath, "resources", "views")
	if err := os.MkdirAll(filepath.Dir(viewsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	sourceDir := filepath.Join("..", "laravelapp", "resources", "views")
	if err := os.CopyFS(viewsDir, os.DirFS(sourceDir)); err != nil {
		t.Fatal(err)
	}

	templatePath := filepath.Join(viewsDir, "issues", "index.html")
	readTemplate := func() string {
		t.Helper()
		b, err := os.ReadFile(templatePath)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	writeTemplate := func(body string) {
		t.Helper()
		if err := os.WriteFile(templatePath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	const anchor = `<h1>{{IssuesTitle}}</h1>`
	original := readTemplate()
	if !strings.Contains(original, anchor) {
		t.Fatalf("issue index template misses anchor %q", anchor)
	}
	writeTemplate(strings.Replace(original, anchor, anchor+`<p id="hot-reload-marker">before</p>`, 1))

	before := renderPageWithBasePath("/w/default/issues", "default", basePath)
	if !strings.Contains(before, `<p id="hot-reload-marker">before</p>`) {
		t.Fatal("first render should read the edited template from disk")
	}

	writeTemplate(strings.Replace(readTemplate(), "before</p>", "after</p>", 1))
	after := renderPageWithBasePath("/w/default/issues", "default", basePath)
	if !strings.Contains(after, `<p id="hot-reload-marker">after</p>`) {
		t.Fatal("second render should pick up the next template edit")
	}
	if strings.Contains(after, "before</p>") {
		t.Fatal("second render should not reuse the first template contents")
	}
}

func TestMissingIssueStoryRendersStyledErrorPage(t *testing.T) {
	body := RenderPage("/w/default/issues/999", "default")
	for _, want := range []string{
		`class="error-page card"`,
		`<p class="error-code">404</p>`,
		"Not found",
		"Back to issues",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error story misses %q", want)
		}
	}
}

func TestEmptyWorkspaceStoryKeepsFixtureInLiveURLs(t *testing.T) {
	body := RenderPage("/workspaces", "empty")
	for _, want := range []string{
		`data-live-events="/workspaces/events?__storybook_fixture=empty"`,
		`data-live-fragment="/workspaces/fragments/list?__storybook_fixture=empty"`,
		`class="empty-state"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("empty workspace story misses %q", want)
		}
	}
}

func TestServeLiveFixtureUsesRequestFixture(t *testing.T) {
	for _, tc := range []struct {
		name       string
		target     string
		wantEmpty  bool
		wantStatus int
	}{
		{"default", "/workspaces/fragments/list", false, http.StatusOK},
		{"empty", "/workspaces/fragments/list?__storybook_fixture=empty", true, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if !ServeLiveFixture(rec, req) {
				t.Fatal("ServeLiveFixture should claim the workspace fragment path")
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			body := rec.Body.String()
			if got := strings.Contains(body, `class="empty-state"`); got != tc.wantEmpty {
				t.Errorf("empty-state present = %v, want %v\n%s", got, tc.wantEmpty, body)
			}
		})
	}
}

func TestRewriteLiveFixtureURLsLeavesFragmentBaseUntouched(t *testing.T) {
	const base = `<section data-live-fragments="/w/default/issues/101/fragments"></section>`
	if got := rewriteLiveFixtureURLs(base, "empty"); got != base {
		t.Errorf("fragment base should stay suffix-compatible: %q", got)
	}
}

func TestLiveFixturePathSelection(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/workspaces/events", true},
		{"/workspaces/fragments/list", true},
		{"/w/default/issues/events", true},
		{"/w/default/issues/fragments/list", true},
		{"/w/default/discussions/events", true},
		{"/w/default/discussions/fragments/list", true},
		{"/w/default/issues/101/events", true},
		{"/w/default/issues/101/fragments/article", true},
		{"/w/default/issues/101/fragments/comments", true},
		{"/w/default/issues/2/events", false},
		{"/w/default/issues/999/events", false},
		{"/w/default/issues/101", false},
		{"/w/missing/issues/events", false},
		{"/w/default/issues/101/events?__storybook_fixture=empty", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if got := isLiveFixturePath(r); got != tc.want {
				t.Errorf("isLiveFixturePath(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}
