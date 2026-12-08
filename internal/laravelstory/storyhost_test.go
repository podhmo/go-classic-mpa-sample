package laravelstory

import (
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
