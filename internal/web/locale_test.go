package web

import (
	"html/template"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestAuthorHTMLForAvatarAndFallbacks(t *testing.T) {
	got := string(authorHTMLFor("en", &store.User{Name: "alice <script>", AvatarKey: "fox"}))
	for _, want := range []string{
		`class="post-author tone-orange"`,
		`aria-hidden="true">🦊`,
		`alice &lt;script&gt;`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("author HTML missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "<script>") {
		t.Errorf("author HTML contains raw script: %s", got)
	}

	for _, u := range []*store.User{
		nil,
		{Name: "bob"},
		{Name: "bob", AvatarKey: "unknown"},
	} {
		got := string(authorHTMLFor("en", u))
		if strings.Contains(got, "post-author") {
			t.Errorf("fallback author HTML unexpectedly has avatar markup: %s", got)
		}
	}
}

func TestHTMLMessageEscapesStringsButKeepsTrustedAuthorMarkup(t *testing.T) {
	funcs := template.FuncMap{}
	messageFuncs(funcs, "en")
	commented := funcs["CommentedHTML"].(func(...any) template.HTML)

	if got := string(commented("<script>")); got != "&lt;script&gt; commented" {
		t.Fatalf("string arg = %q, want escaped input", got)
	}
	got := string(commented(authorHTMLFor("en", &store.User{Name: "alice", AvatarKey: "fox"})))
	if !strings.Contains(got, `class="post-author tone-orange"`) || !strings.HasSuffix(got, " commented") {
		t.Fatalf("trusted author markup = %q", got)
	}
}
