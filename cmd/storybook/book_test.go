package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/minigo/x/storybook"
	"github.com/podhmo/minigo/x/testkit"
)

const webDir = "../../internal/web"

func newBook() *Book {
	b := &Book{Book: &storybook.Book{Dir: webDir, Tag: "story", Setup: bindApp}}
	b.Fallback = b.appHandler()
	return b
}

func TestStoryStoreContracts(t *testing.T) {
	var report bytes.Buffer
	err := testkit.Run(t.Context(), testkit.Options{
		Dir:         webDir,
		Out:         &report,
		Verbose:     true,
		Run:         `Test(Issue|Discussion)ContractStoryStore`,
		Tagged:      "story",
		Timeout:     30 * time.Second,
		TestTimeout: 10 * time.Second,
		Isolate:     true,
		Setup:       bindApp,
	})
	reportText := report.String()
	if err != nil {
		t.Fatalf("minigo tagged tests: %v\n%s", err, reportText)
	}
	for _, want := range []string{
		"--- PASS: TestIssueContractStoryStore",
		"--- PASS: TestDiscussionContractStoryStore",
	} {
		if !strings.Contains(reportText, want) {
			t.Fatalf("minigo tagged tests missing %q:\n%s", want, reportText)
		}
	}
}

func TestWatchRequiresHTTP(t *testing.T) {
	err := run(context.Background(), []string{"-watch", webDir}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "-watch requires -http") {
		t.Fatalf("want -watch requires -http, got %v", err)
	}
}

// TestRenderAllStories exercises the whole app story corpus through the
// interpreter. Discovery alone is not enough: fixture construction,
// markdown rendering, template execution and handler replay all fail at
// render time when minigo cannot represent a value the app uses. The
// upstream check owns the render loop; this test adds the app-specific
// grouping hygiene rule.
func TestRenderAllStories(t *testing.T) {
	b := newBook()
	stories, err := b.Stories()
	if err != nil {
		t.Fatal(err)
	}
	for _, story := range stories {
		if story.Kind != storybook.KindHTTP && (story.Group == "" || story.GroupInferred) {
			t.Errorf("%s group = %q inferred=%v; declare //storybook:rendergroup", story.Name, story.Group, story.GroupInferred)
		}
	}
	if err := b.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderAllLaravelStories(t *testing.T) {
	b := &Book{Book: &storybook.Book{Dir: "../../internal/laravelstory/stories", Tag: "story", Setup: bindApp}}
	stories, err := b.Stories()
	if err != nil {
		t.Fatal(err)
	}
	if len(stories) == 0 {
		t.Fatal("no Laravel stories discovered")
	}
	for _, story := range stories {
		if story.Kind != storybook.KindHTTP && (story.Group == "" || story.GroupInferred) {
			t.Errorf("%s group = %q inferred=%v; declare //storybook:rendergroup", story.Name, story.Group, story.GroupInferred)
		}
	}
	if err := b.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func newTestLibrary(t *testing.T) *storybook.Library {
	t.Helper()
	lib, err := newLibrary(bookSpecs{
		{name: "classic", dir: webDir},
		{name: "laravel", dir: "../../internal/laravelstory/stories"},
	}, "story", nil, "classic")
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// The library lanes keep independent render boundaries behind one index:
// classic still interprets internal/web, while Laravel stories use their
// compiled host boundary. The shared /static path intentionally resolves
// in entry order, so classic owns the application assets here.
func TestLibraryServesClassicAndLaravelStories(t *testing.T) {
	srv := httptest.NewServer(newTestLibrary(t).Handler())
	defer srv.Close()

	get := func(path string) (int, string) {
		t.Helper()
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}

	status, body := get("/")
	if status != http.StatusOK {
		t.Fatalf("library index status %d, want 200\n%s", status, body)
	}
	for _, want := range []string{
		"/books/classic/story/StoryIssueList",
		"/books/laravel/story/StoryLaravelIssueList",
		"classic/StoryIssueList",
		"laravel/StoryLaravelIssueList",
		`href="#lane-classic"`,
		`href="#lane-laravel"`,
		`<details class="lane" id="lane-classic" open`,
		`<details class="lane" id="lane-laravel" open`,
		"/books/classic/grid/renderIssueList",
		"/books/laravel/grid/renderLaravelIssueIndex",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("library index misses %q", want)
		}
	}

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/books/classic/story/StoryIssueList", "Improve responsive layout"},
		{"/books/laravel/story/StoryLaravelIssueList", "Migrate the issue list"},
		{"/static/app.css", "--bg-light"},
	} {
		status, body := get(tc.path)
		if status != http.StatusOK {
			t.Errorf("GET %s status %d, want 200\n%s", tc.path, status, body)
			continue
		}
		if !strings.Contains(body, tc.want) {
			t.Errorf("GET %s misses %q", tc.path, tc.want)
		}
	}
}

func TestLibraryEmbeddedGridUsesSingleWidthControl(t *testing.T) {
	srv := httptest.NewServer(newTestLibrary(t).Handler())
	defer srv.Close()

	get := func(path string) string {
		t.Helper()
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status %d, want 200\n%s", path, resp.StatusCode, body)
		}
		return string(body)
	}

	index := get("/?g=classic%2FrenderIssueList&w=360")
	if !strings.Contains(index, `src="/books/classic/grid/renderIssueList?embed=1&amp;w=360`) {
		t.Error("embedded grid iframe should carry embed=1 and the selected width")
	}
	embedded := get("/books/classic/grid/renderIssueList?embed=1&w=360")
	if strings.Contains(embedded, `<div class="viewport">`) {
		t.Error("embedded grid should hide its own viewport switcher")
	}
	direct := get("/books/classic/grid/renderIssueList?w=360")
	if !strings.Contains(direct, `<div class="viewport">`) {
		t.Error("direct grid should keep its own viewport switcher")
	}
}

func TestLibraryServesLaravelLiveFixtureEndpoints(t *testing.T) {
	srv := httptest.NewServer(newTestLibrary(t).Handler())
	defer srv.Close()

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/workspaces/fragments/list", `id="workspace-list"`},
		{"/workspaces/fragments/list?__storybook_fixture=empty", `class="empty-state"`},
		{"/w/default/issues/fragments/list", `id="issue-list"`},
		{"/w/default/discussions/fragments/list", `id="discussion-list"`},
		{"/w/default/issues/101/fragments/article", `id="issue-article"`},
		{"/w/default/issues/101/fragments/comments", `id="issue-meta"`},
	} {
		resp, err := srv.Client().Get(srv.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status %d, want 200\n%s", tc.path, resp.StatusCode, body)
			continue
		}
		if !strings.Contains(string(body), tc.want) {
			t.Errorf("GET %s misses %q", tc.path, tc.want)
		}
	}

	for _, path := range []string{
		"/workspaces/events",
		"/w/default/issues/events",
		"/w/default/discussions/events",
		"/w/default/issues/101/events",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			cancel()
			t.Fatalf("GET %s events: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s events status %d, want 200", path, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
			t.Errorf("GET %s events content type %q, want event stream", path, ct)
		}
		resp.Body.Close()
		cancel()
	}
}

// In library mode the library, not an individual Book, owns the reload
// broadcaster. The classic fallback must still receive that shared script;
// otherwise app pages would silently drop out of the live-reload loop.
func TestLibraryFallbackUsesLibraryLiveReload(t *testing.T) {
	lib := newTestLibrary(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := lib.Watch(ctx, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(lib.Handler())
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/issues")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fallback status %d, want 200\n%s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `src="/_livereload.js"`) {
		t.Error("fallback HTML should use the library live-reload script")
	}
}

func TestLibraryRejectsUnsupportedModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"export", []string{"-o", "/tmp/book", "-book", "classic=" + webDir}, "static export"},
		{"positional", []string{"-http", ":0", "-book", "classic=" + webDir, webDir}, "positional"},
		{"shared static", []string{"-http", ":0", "-static", "../../internal/web/static", "-book", "classic=" + webDir}, "-static"},
		{"unknown fallback", []string{"-list", "-book", "classic=" + webDir, "-app-fallback", "laravel"}, "app fallback"},
		{"duplicate name", []string{"-list", "-book", "classic=" + webDir, "-book", "classic=../../internal/laravelstory/stories"}, "duplicate book name"},
		{"slash name", []string{"-list", "-book", "x/y=" + webDir}, "must not contain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := run(context.Background(), tc.args, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

// The catch-all mount routes every non-storybook path through the app's
// real mux via StoryHttpApp — the storybook doubles as a fake-data
// instance of the app, so browser JS has live endpoints to hit.
func TestAppMount(t *testing.T) {
	srv := httptest.NewServer(newBook().Handler())
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index status %d, want 200", resp.StatusCode)
	}

	resp, err = srv.Client().Get(srv.URL + "/issues")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("app GET status %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(string(body), "<!DOCTYPE") || !strings.Contains(string(body), "Improve responsive layout") {
		t.Error("app mount should render the real issue list")
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src") {
		t.Errorf("app response should carry the app's CSP, got %q", csp)
	}

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	post := func(form string, headers map[string]string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/w/default/issues/2/comments", strings.NewReader(form))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(body)
	}
	resp, body2 := post("body=via+fetch", map[string]string{"X-Partial": "1"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("partial POST status %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(body2, `class="card comment"`) || strings.Contains(body2, "<!DOCTYPE") {
		t.Error("partial POST should answer the comment fragment")
	}
	resp, _ = post("body=classic", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("plain POST status %d, want 303 (client must not follow)", resp.StatusCode)
	}
}

func TestAppMountSSEStreams(t *testing.T) {
	srv := httptest.NewServer(newBook().Handler())
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/w/default/issues/2/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 3 * time.Second
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("SSE content type %q, want text/event-stream", ct)
	}
	buf := make([]byte, len("retry: 3000\n\n"))
	initialRead := make(chan error, 1)
	go func() {
		_, err := io.ReadFull(resp.Body, buf)
		initialRead <- err
	}()
	select {
	case err := <-initialRead:
		if err != nil {
			t.Fatalf("read initial SSE frame: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out reading initial SSE frame")
	}
	if string(buf) != "retry: 3000\n\n" {
		t.Fatalf("initial SSE frame %q", string(buf))
	}

	readResult := make(chan error, 1)
	go func() {
		var one [1]byte
		_, err := resp.Body.Read(one[:])
		readResult <- err
	}()
	select {
	case err := <-readResult:
		t.Fatalf("SSE closed after the initial frame: %v", err)
	case <-time.After(200 * time.Millisecond):
		// No EOF: the stream is still open even though no heartbeat is due yet.
	}
}
