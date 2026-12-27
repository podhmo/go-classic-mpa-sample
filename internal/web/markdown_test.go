package web

import (
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestRenderMarkdownBasics(t *testing.T) {
	out := string(renderMarkdown("# Hi\n\nsome **bold** text"))
	for _, want := range []string{"<h1>Hi</h1>", "<strong>bold</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q, got: %s", want, out)
		}
	}
}

func TestRenderMarkdownCodeBlock(t *testing.T) {
	out := string(renderMarkdown("```go\nfmt.Println(\"<x>\")\n```"))
	want := "<figure class=\"code-block\"><figcaption>go</figcaption><pre><code class=\"language-go\">fmt.Println(&quot;&lt;x&gt;&quot;)\n</code></pre>\n</figure>\n"
	if out != want {
		t.Errorf("fenced code block mismatch:\ngot:  %q\nwant: %q", out, want)
	}
}

func TestRenderMarkdownCodeBlockWithoutLanguage(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "fenced without language",
			src:  "```\nplain\n```",
			want: "<pre><code>plain\n</code></pre>\n",
		},
		{
			name: "fenced with whitespace-only info",
			src:  "```   \nplain\n```",
			want: "<pre><code>plain\n</code></pre>\n",
		},
		{
			name: "indented code block",
			src:  "    indented",
			want: "<pre><code>indented\n</code></pre>\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(renderMarkdown(tc.src)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderMarkdownCodeBlockEscapesLanguage(t *testing.T) {
	out := string(renderMarkdown("```<script>&\"x\"\ncode\n```"))
	if strings.Contains(out, "<script>") {
		t.Errorf("raw HTML in language must be escaped, got: %s", out)
	}
	wantCaption := `<figure class="code-block"><figcaption>&lt;script&gt;&amp;&quot;x&quot;</figcaption>`
	if !strings.HasPrefix(out, wantCaption) {
		t.Errorf("expected escaped figcaption %q, got: %q", wantCaption, out)
	}
}

func TestRenderMarkdownHardWraps(t *testing.T) {
	// Single newlines were preserved by pre-wrap in plaintext mode; keep
	// that behavior so existing bodies don't lose their line breaks.
	out := string(renderMarkdown("line1\nline2"))
	if !strings.Contains(out, "line1<br>") {
		t.Errorf("single newline should render as <br>, got: %s", out)
	}
}

func TestRenderMarkdownOmitsRawHTML(t *testing.T) {
	out := string(renderMarkdown("<script>alert(1)</script>"))
	if strings.Contains(out, "<script>") {
		t.Errorf("raw HTML must not reach the page, got: %s", out)
	}
}

func TestRenderMarkdownSanitizesLinkURLs(t *testing.T) {
	out := string(renderMarkdown("[x](javascript:alert(1))\n\n![i](javascript:alert(1))"))
	if strings.Contains(out, "javascript:") {
		t.Errorf("dangerous URL schemes must be stripped, got: %s", out)
	}
}

func TestRenderMarkdownAlert(t *testing.T) {
	out := string(renderMarkdown("> [!WARNING]\n> Be careful."))
	for _, want := range []string{
		`class="markdown-alert markdown-alert-warning"`,
		`class="markdown-alert-title"`,
		"<p>Be careful.</p>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("alert output missing %q, got: %s", want, out)
		}
	}

	// A blockquote without the [!KIND] marker stays a plain blockquote.
	if out := string(renderMarkdown("> plain")); !strings.Contains(out, "<blockquote>") {
		t.Errorf("plain quote should render as blockquote, got: %s", out)
	}
}

func TestRenderMarkdownGFM(t *testing.T) {
	out := string(renderMarkdown("- [x] done\n- [ ] todo\n\n~~old~~"))
	for _, want := range []string{`type="checkbox"`, "<del>old</del>"} {
		if !strings.Contains(out, want) {
			t.Errorf("GFM output missing %q, got: %s", want, out)
		}
	}
}

func TestMarkdownLRUEvictsLeastRecentlyUsed(t *testing.T) {
	cache := newMarkdownLRU(2)
	key1 := markdownCacheKey([]byte("one"))
	key2 := markdownCacheKey([]byte("two"))
	key3 := markdownCacheKey([]byte("three"))
	cache.add(key1, "<p>one</p>")
	cache.add(key2, "<p>two</p>")
	if got, ok := cache.get(key1); !ok || got != "<p>one</p>" {
		t.Fatalf("get key1 = %q/%v", got, ok)
	}
	cache.add(key3, "<p>three</p>")
	if _, ok := cache.get(key2); ok {
		t.Error("key2 should be evicted after key1 was refreshed")
	}
	if _, ok := cache.get(key1); !ok {
		t.Error("key1 should remain as a recently used entry")
	}
	if _, ok := cache.get(key3); !ok {
		t.Error("key3 should be cached")
	}
}

func TestRenderMarkdownUsesCacheWithoutChangingOutput(t *testing.T) {
	input := "# cached\n\nsome **bold** text"
	first := renderMarkdown(input)
	second := renderMarkdown(input)
	if first != second {
		t.Fatalf("cached output changed: %q then %q", first, second)
	}
	if !strings.Contains(string(second), "<strong>bold</strong>") {
		t.Errorf("cached output lost markdown rendering: %s", second)
	}

	// Prove the second call really reads the cache rather than merely
	// rendering the same output twice: replacing the entry changes what the
	// next call returns. The sentinel input is test-only, so poisoning it
	// cannot affect real pages.
	key := markdownCacheKeyForWorkspace("", []byte(input))
	t.Cleanup(func() { renderedMarkdown.add(key, first) })
	renderedMarkdown.add(key, "<p>cache sentinel</p>")
	if got := renderMarkdown(input); got != "<p>cache sentinel</p>" {
		t.Fatalf("renderMarkdown after cache replacement = %q, want sentinel", got)
	}
}

func TestRenderMarkdownIssueRefs(t *testing.T) {
	ws := &store.Workspace{Slug: "default"}
	got := string(renderMarkdownForWorkspace(ws, "see #12 and #3"))
	if !strings.Contains(got, `href="/w/default/issues/12"`) || !strings.Contains(got, `>#12</a>`) {
		t.Fatalf("issue refs not linked: %s", got)
	}
}

func TestRenderMarkdownIssueRefKeepsHardBreak(t *testing.T) {
	got := string(renderMarkdownForWorkspace(&store.Workspace{Slug: "default"}, "see #12  \nnext"))
	if !strings.Contains(got, "<br") {
		t.Fatalf("hard break after issue ref was lost: %s", got)
	}
}

func TestRenderMarkdownIssueRefsSkipCodeAndLinks(t *testing.T) {
	ws := &store.Workspace{Slug: "default"}
	got := string(renderMarkdownForWorkspace(ws, "`#12`\n\n```\n#12\n```\n\n[#12](/already)"))
	if strings.Count(got, `href="/w/default/issues/12"`) != 0 {
		t.Fatalf("code or existing link was rewritten: %s", got)
	}
}

func TestRenderMarkdownIssueRefCacheSeparatesWorkspaces(t *testing.T) {
	a := string(renderMarkdownForWorkspace(&store.Workspace{Slug: "alpha"}, "see #12"))
	b := string(renderMarkdownForWorkspace(&store.Workspace{Slug: "beta"}, "see #12"))
	if !strings.Contains(a, `/w/alpha/issues/12`) || !strings.Contains(b, `/w/beta/issues/12`) {
		t.Fatalf("workspace-specific cache entries collided:\na=%s\nb=%s", a, b)
	}
}

func TestMarkdownPreviewEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Post(srv.URL+"/w/default/preview", "application/x-www-form-urlencoded", strings.NewReader("body=see+%2312"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, body %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `href="/w/default/issues/12"`) {
		t.Fatalf("preview missing workspace issue link: %s", body)
	}
}

func TestMarkdownPreviewRejectsOversizedForm(t *testing.T) {
	srv, _ := newTestServer(t)
	body := "body=" + strings.Repeat("x", maxFormBytes)
	resp, err := srv.Client().Post(srv.URL+"/w/default/preview", "application/x-www-form-urlencoded", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		got, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 413; body prefix %q", resp.StatusCode, got[:min(len(got), 80)])
	}
}

func TestDraftPostedCookieOnlyAfterSuccessfulClassicPost(t *testing.T) {
	srv, _ := newTestServer(t)
	key := "draft:anonymous:/w/default/issues/new:f-body"
	resp := postForm(t, noRedirectClient(), srv.URL+"/w/default/issues", url.Values{
		"title": {"draft probe"}, "body": {"body"}, "draft_key": {key},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("success status = %d", resp.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(key) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, key)
	}

	resp = postForm(t, noRedirectClient(), srv.URL+"/w/default/issues", url.Values{
		"body": {"missing title"}, "draft_key": {key},
	})
	resp.Body.Close()
	if resp.StatusCode == http.StatusSeeOther {
		t.Fatal("invalid create unexpectedly redirected")
	}
	for _, c := range resp.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			t.Fatalf("invalid create set draft cookie: %#v", c)
		}
	}
}
