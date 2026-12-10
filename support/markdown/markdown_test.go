package markdown

import (
	"strings"
	"testing"
)

func TestRenderBasics(t *testing.T) {
	out := string(Render("# Hi\n\nsome **bold** text"))
	for _, want := range []string{"<h1>Hi</h1>", "<strong>bold</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q, got: %s", want, out)
		}
	}
}

func TestRenderOmitsRawHTMLAndSanitizesLinks(t *testing.T) {
	out := string(Render("<script>alert(1)</script>\n\n[x](javascript:alert(1))"))
	if strings.Contains(out, "<script>") || strings.Contains(out, "javascript:") {
		t.Fatalf("unsafe HTML or URL reached output: %s", out)
	}
}

func TestRenderIssueRefs(t *testing.T) {
	got := string(RenderForWorkspaceSlug("default", "see #12 and #3"))
	if !strings.Contains(got, `href="/w/default/issues/12"`) || !strings.Contains(got, `>#12</a>`) {
		t.Fatalf("issue refs not linked: %s", got)
	}
}

func TestRenderIssueRefsSkipCodeAndLinks(t *testing.T) {
	got := string(RenderForWorkspaceSlug("default", "`#12`\n\n```\n#12\n```\n\n[#12](/already)"))
	if strings.Count(got, `href="/w/default/issues/12"`) != 0 {
		t.Fatalf("code or existing link was rewritten: %s", got)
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

func TestRenderUsesCacheWithoutChangingOutput(t *testing.T) {
	input := "# cached\n\nsome **bold** text"
	first := Render(input)
	second := Render(input)
	if first != second {
		t.Fatalf("cached output changed: %q then %q", first, second)
	}

	key := markdownCacheKeyForWorkspace("legacy", "", []byte(input))
	t.Cleanup(func() { renderedMarkdown.add(key, first) })
	renderedMarkdown.add(key, "<p>cache sentinel</p>")
	if got := Render(input); got != "<p>cache sentinel</p>" {
		t.Fatalf("Render after cache replacement = %q, want sentinel", got)
	}
}

func TestIssueRefCacheSeparatesWorkspaces(t *testing.T) {
	a := string(RenderForWorkspaceSlug("alpha", "see #12"))
	b := string(RenderForWorkspaceSlug("beta", "see #12"))
	if !strings.Contains(a, `/w/alpha/issues/12`) || !strings.Contains(b, `/w/beta/issues/12`) {
		t.Fatalf("workspace-specific cache entries collided:\na=%s\nb=%s", a, b)
	}
}
