package web

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestCSRFRejectsCrossSitePost(t *testing.T) {
	srv, f := newTestServer(t)
	f.addIssue("CSRF target", "", store.StatusOpen, time.Now())

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/w/default/issues",
		strings.NewReader("title=hi"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}

	// Same-site requests keep working.
	req2, err := http.NewRequest(http.MethodPost, srv.URL+"/w/default/issues",
		strings.NewReader("title=ok"))
	if err != nil {
		t.Fatal(err)
	}
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Sec-Fetch-Site", "same-origin")
	resp2, err := noRedirectClient().Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusSeeOther {
		t.Fatalf("same-site POST status = %d, want 303", resp2.StatusCode)
	}
}

func TestUnsupportedMethodRenders405(t *testing.T) {
	srv, _ := newTestServer(t)
	// The catch-alls are method-scoped (GET/POST only), so a disallowed
	// method on a known path falls through to the mux's automatic 405.
	req, err := http.NewRequest(http.MethodDelete, srv.URL+"/w/default/issues", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", resp.StatusCode)
	}
}

func TestScopedRoutesUseCountFreeWorkspaceLookup(t *testing.T) {
	srv, f := newTestServer(t)
	seedIssues(t, f)
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if f.workspaceRefBySlugCalls != 1 || f.workspaceBySlugCalls != 0 {
		t.Fatalf("workspace lookup calls = ref %d full %d, want 1/0", f.workspaceRefBySlugCalls, f.workspaceBySlugCalls)
	}
}

func TestWorkspaceDeleteUsesCountedWorkspaceLookup(t *testing.T) {
	srv, f := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/w/default/delete")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if f.workspaceRefBySlugCalls != 0 || f.workspaceBySlugCalls != 1 {
		t.Fatalf("workspace lookup calls = ref %d full %d, want 0/1", f.workspaceRefBySlugCalls, f.workspaceBySlugCalls)
	}
}

func TestUnknownPath404(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/definitely-not-here")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

type cssTopLevelRule struct {
	prelude string
	block   bool
}

func scanCSSTopLevelRules(css string) []cssTopLevelRule {
	var rules []cssTopLevelRule
	var prelude strings.Builder
	depth := 0
	var quote byte
	escaped := false
	inComment := false
	for i := 0; i < len(css); i++ {
		c := css[i]
		if inComment {
			if c == '*' && i+1 < len(css) && css[i+1] == '/' {
				inComment = false
				i++
			}
			continue
		}
		if quote != 0 {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == quote {
				quote = 0
			}
			if depth == 0 {
				prelude.WriteByte(c)
			}
			continue
		}
		if c == '/' && i+1 < len(css) && css[i+1] == '*' {
			inComment = true
			i++
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			if depth == 0 {
				prelude.WriteByte(c)
			}
			continue
		}
		if depth == 0 {
			switch c {
			case '{':
				rules = append(rules, cssTopLevelRule{prelude: strings.TrimSpace(prelude.String()), block: true})
				prelude.Reset()
				depth = 1
			case ';':
				rules = append(rules, cssTopLevelRule{prelude: strings.TrimSpace(prelude.String())})
				prelude.Reset()
			default:
				prelude.WriteByte(c)
			}
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
		}
	}
	return rules
}

func stripCSSComments(css string) string {
	var out strings.Builder
	out.Grow(len(css))
	var quote byte
	escaped := false
	for i := 0; i < len(css); i++ {
		c := css[i]
		if quote != 0 {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(css) && css[i+1] == '*' {
			i += 2
			for ; i+1 < len(css); i++ {
				if css[i] == '*' && css[i+1] == '/' {
					i++
					break
				}
			}
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

func cssClassSelectors(css string) map[string]bool {
	classes := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])\.(-?[A-Za-z_][A-Za-z0-9_-]*)`).FindAllStringSubmatch(css, -1) {
		classes[match[1]] = true
	}
	return classes
}

func TestStaticCSS(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/css") {
		t.Fatalf("Content-Type = %q, want text/css", ct)
	}
	body := getBody(t, resp)
	css := stripCSSComments(body)

	t.Run("layer order and no unlayered rules", func(t *testing.T) {
		rules := scanCSSTopLevelRules(css)
		wantLayers := []string{"reset", "base", "layout", "components", "utilities", "overrides"}
		if len(rules) < len(wantLayers)+1 || rules[0].block || rules[0].prelude != "@layer "+strings.Join(wantLayers, ", ") {
			t.Fatalf("app.css must start with one @layer order statement followed only by layer blocks; got %#v", rules)
		}
		counts := map[string]int{}
		lastIndex := -1
		for i, rule := range rules[1:] {
			name, isLayer := strings.CutPrefix(rule.prelude, "@layer ")
			index := slices.Index(wantLayers, name)
			if !rule.block || !isLayer || index < 0 {
				t.Errorf("top-level rule %d = %#v; move this style into one of the declared layers", i+1, rule)
				continue
			}
			if index < lastIndex {
				t.Errorf("@layer %s appears after a later layer; keep blocks in the declared order %s", name, strings.Join(wantLayers, ", "))
			}
			lastIndex = index
			counts[name]++
		}
		for _, layer := range wantLayers {
			if counts[layer] != 1 {
				t.Errorf("app.css has %d @layer %s blocks; keep exactly one block per layer", counts[layer], layer)
			}
		}
	})

	t.Run("custom property references are defined", func(t *testing.T) {
		defined := map[string]bool{}
		for _, match := range regexp.MustCompile(`(--[A-Za-z0-9_-]+)\s*:`).FindAllStringSubmatch(css, -1) {
			defined[match[1]] = true
		}
		// These are input hooks whose values intentionally come from outside
		// app.css. Keep exceptions individual: a missing token must be fixed in
		// the stylesheet, not hidden by broad pattern-based filtering.
		externalInputs := map[string]string{
			"--label-color": "label templates inject the DB color in a style attribute",
			"--toast-lift":  "toast.js injects the measured stack offset",
		}
		undefined := map[string]bool{}
		for _, match := range regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)`).FindAllStringSubmatch(css, -1) {
			name := match[1]
			if !defined[name] && externalInputs[name] == "" {
				undefined[name] = true
			}
		}
		if len(undefined) > 0 {
			names := make([]string, 0, len(undefined))
			for name := range undefined {
				names = append(names, name)
			}
			sort.Strings(names)
			t.Errorf("app.css references undefined custom properties %s; define each token or document one exact external input in TestStaticCSS", strings.Join(names, ", "))
		}
	})

	t.Run("dynamic class family safelist", func(t *testing.T) {
		families := []struct {
			name       string
			prefix     string
			expansions []string
			styled     []string
		}{
			{
				name:       "issue/PR status badge",
				prefix:     "badge",
				expansions: []string{"badge-open", "badge-closed", "badge-merged"},
				styled:     []string{"badge-open", "badge-closed", "badge-merged"},
			},
			{
				name:       "file change status badge",
				prefix:     "badge-file",
				expansions: []string{"badge-file-M", "badge-file-A", "badge-file-D", "badge-file-R"},
				styled:     []string{"badge-file-M", "badge-file-A", "badge-file-D", "badge-file-R"},
			},
			{
				name:       "diff line kind",
				prefix:     "diff",
				expansions: []string{"diff-meta", "diff-hunk", "diff-ctx", "diff-add", "diff-del"},
				// diff-ctx is a semantic row marker without its own visual rule.
				// Do not treat that as dead CSS or missing CSS; only the styled
				// rows need selectors here.
				styled: []string{"diff-meta", "diff-hunk", "diff-add", "diff-del"},
			},
		}
		familyByPrefix := map[string]int{}
		for i, family := range families {
			familyByPrefix[family.prefix] = i
		}

		entries, err := templateFS.ReadDir("templates")
		if err != nil {
			t.Fatal(err)
		}
		var classAttrs strings.Builder
		classAttr := regexp.MustCompile(`(?s)class\s*=\s*"([^"]*)"`)
		collectTemplate := func(body []byte) {
			for _, match := range classAttr.FindAllStringSubmatch(string(body), -1) {
				classAttrs.WriteString(match[1])
				classAttrs.WriteByte('\n')
			}
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
				continue
			}
			body, err := templateFS.ReadFile("templates/" + entry.Name())
			if err != nil {
				t.Fatal(err)
			}
			collectTemplate(body)
		}
		// Pull diff/file pages are owned by the Laravel surface while app.css
		// remains shared. Scan those templates too so the safelist follows the
		// markup that actually generates the dynamic classes.
		err = filepath.WalkDir("../laravelapp/resources/views", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			collectTemplate(body)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		found := map[string]int{}
		for _, match := range regexp.MustCompile(`\b([a-z][a-z0-9-]*)-\{\{`).FindAllStringSubmatch(classAttrs.String(), -1) {
			prefix := match[1]
			if _, ok := familyByPrefix[prefix]; !ok {
				t.Errorf("templates generate dynamic class family %q outside the safelist; add exact known expansions here or render static class names instead", prefix)
				continue
			}
			found[prefix]++
		}

		cssClasses := cssClassSelectors(css)
		for _, family := range families {
			if found[family.prefix] == 0 {
				t.Errorf("no template still generates the %s family (%s-*); remove the safelist entry or restore the dynamic renderer", family.name, family.prefix)
			}
			expansions := map[string]bool{}
			for _, class := range family.expansions {
				expansions[class] = true
			}
			for _, class := range family.styled {
				if !expansions[class] {
					t.Errorf("%s styled class .%s is missing from the exact safelist expansions; keep the test data internally consistent", family.name, class)
				}
				if !cssClasses[class] {
					t.Errorf("%s styled class .%s has no class selector in app.css; restore the rule or update this exact family after auditing the generated markup", family.name, class)
				}
			}
		}
	})

	t.Run("cross-document view transition opt-in", func(t *testing.T) {
		layout, err := templateFS.ReadFile("templates/layout.html")
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`@media\s*\(prefers-reduced-motion:\s*no-preference\)\s*\{\s*@view-transition\s*\{\s*navigation:\s*auto`).Match(layout) {
			t.Error("layout.html lost the inline reduced-motion-gated @view-transition navigation opt-in required before app.css loads")
		}
	})

	t.Run("text follows browser font size", func(t *testing.T) {
		// Text must follow the browser/OS text size: no px font sizes, and no
		// root font-size override that would defeat <meta name="text-scale">.
		if m := regexp.MustCompile(`font-size:\s*[0-9.]+px`).FindString(css); m != "" {
			t.Errorf("app.css uses a px font size: %q", m)
		}
		if regexp.MustCompile(`(?s)(?:^|[}\s])(?::root|html)\s*\{[^}]*font-size`).MatchString(css) {
			t.Error("app.css overrides the root font size")
		}
	})

	t.Run("content visibility keeps skipped comments addressable", func(t *testing.T) {
		// content-visibility: auto without a placeholder size collapses skipped
		// elements to 0px and makes the scrollbar jump.
		for _, m := range regexp.MustCompile(`\{[^}]*content-visibility:\s*auto[^}]*\}`).FindAllString(css, -1) {
			if !strings.Contains(m, "contain-intrinsic-") {
				t.Errorf("content-visibility: auto without contain-intrinsic-size: %q", m)
			}
		}
		// Skipped content leaves the accessibility tree, so the long-thread rule
		// must skip only the comment body — the <li> and its permalink stay in
		// the AX tree (bugs.md #23). Guard against the rule ever being moved
		// back onto .comment itself.
		cv := regexp.MustCompile(`([^{}]+)\{[^}]*content-visibility:\s*auto`).FindStringSubmatch(css)
		if cv == nil || !strings.Contains(cv[1], ".comment-body") {
			t.Errorf("content-visibility must target .comment-body, got selector %q", cv)
		}
	})
}

func TestStaticAssetsUseGzipAndETag(t *testing.T) {
	srv, _ := newTestServer(t)
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/static/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("ETag is empty")
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if !strings.Contains(string(body), "@view-transition") {
		t.Error("decompressed app.css lost its content")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/static/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("If-None-Match", etag)
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want 304", resp.StatusCode)
	}
	if body, err := io.ReadAll(resp.Body); err != nil || len(body) != 0 {
		t.Errorf("304 body length/error = %d/%v, want empty", len(body), err)
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/static/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	identityETag := resp.Header.Get("ETag")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("identity status = %d, want 200", resp.StatusCode)
	}
	if identityETag == "" || identityETag == etag {
		t.Fatalf("identity ETag = %q, want a tag distinct from gzip %q", identityETag, etag)
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/static/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("If-None-Match", etag)
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cross-encoding conditional status = %d, want 200", resp.StatusCode)
	}
}

func TestVersionedStaticAssetsAreImmutable(t *testing.T) {
	srv, _ := newTestServer(t)
	versioned := staticURL("app.css")
	if !regexp.MustCompile(`^/static/app\.css\?v=[a-f0-9]{16}$`).MatchString(versioned) {
		t.Fatalf("staticURL(app.css) = %q, want content-versioned URL", versioned)
	}

	resp, err := srv.Client().Get(srv.URL + versioned)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("versioned status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("versioned Cache-Control = %q, want immutable", got)
	}

	resp, err = srv.Client().Get(srv.URL + "/static/app.css?v=stale")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("stale-version status = %d, want 404", resp.StatusCode)
	}

	resp, err = srv.Client().Get(srv.URL + "/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=3600" {
		t.Fatalf("unversioned Cache-Control = %q, want one-hour fallback", got)
	}
}

func TestVersionedStaticModuleImports(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + staticURL("page-detail.js"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body := getBody(t, resp)
	dependencyURL := "/static/enter-submit.js?v=" + staticBuildVersion()
	if !strings.Contains(body, `"./`+strings.TrimPrefix(dependencyURL, "/static/")+`"`) {
		t.Error("page-detail.js import was not rewritten to the versioned URL")
	}
	depResp, err := srv.Client().Get(srv.URL + dependencyURL)
	if err != nil {
		t.Fatal(err)
	}
	depResp.Body.Close()
	if depResp.StatusCode != http.StatusOK {
		t.Fatalf("rewritten dependency status = %d, want 200", depResp.StatusCode)
	}
	if got := depResp.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("rewritten dependency Cache-Control = %q, want immutable", got)
	}
	if strings.Contains(body, `"./enter-submit.js"`) {
		t.Error("page-detail.js still contains an unversioned relative import")
	}

	resp, err = srv.Client().Get(srv.URL + "/static/page-detail.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	fallbackBody := getBody(t, resp)
	if !strings.Contains(fallbackBody, `"./enter-submit.js"`) {
		t.Error("unversioned fallback should keep raw unversioned imports")
	}
	if strings.Contains(fallbackBody, `"./enter-submit.js?v=`) {
		t.Error("unversioned fallback must not pin imports to one deploy version")
	}
}

func TestModulePreloadsIncludeTransitiveDependencies(t *testing.T) {
	detail := modulePreloads("page-detail.js")
	wantDetail := []string{
		"announcer.js", "clipboard.js", "comment-submit-disabled.js", "copy-markdown.js",
		"copy-permalink.js", "dom-hooks.js", "enter-submit.js", "form-errors.js",
		"fragments.js", "i18n.js", "leave-guard.js", "live-updates.js", "markdown-editor.js",
		"partial-submit.js", "toast.js",
	}
	if len(detail) != len(wantDetail) {
		t.Fatalf("page-detail preload count = %d (%v), want %d", len(detail), detail, len(wantDetail))
	}
	seen := map[string]bool{}
	for _, name := range detail {
		if name == "page-detail.js" {
			t.Errorf("preload graph contains its entrypoint")
		}
		if seen[name] {
			t.Errorf("preload graph repeats %q", name)
		}
		seen[name] = true
	}
	for _, name := range wantDetail {
		if !seen[name] {
			t.Errorf("preload graph missing %q", name)
		}
	}

	form := modulePreloads("page-form.js")
	wantForm := map[string]bool{
		"announcer.js": true, "dom-hooks.js": true, "enter-submit.js": true,
		"form-errors.js": true, "i18n.js": true, "leave-guard.js": true, "markdown-editor.js": true,
	}
	if len(form) != len(wantForm) {
		t.Fatalf("page-form preload count = %d (%v), want %d", len(form), form, len(wantForm))
	}
	for _, name := range form {
		if !wantForm[name] {
			t.Errorf("unexpected page-form preload %q", name)
		}
	}
}

func TestDetailModulePreloadsAreInHead(t *testing.T) {
	srv, f := newTestServer(t)
	f.addIssue("Preload me", "", store.StatusOpen, time.Now())
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues/1")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	headEnd := strings.Index(body, "</head>")
	preload := strings.Index(body, `<link rel="modulepreload" href="`+staticURL("fragments.js")+`"`)
	script := strings.Index(body, `<script type="module" src="`+staticURL("page-detail.js")+`"`)
	if headEnd < 0 || preload < 0 || script < 0 {
		t.Fatalf("missing head/modulepreload/script markers (head=%d preload=%d script=%d)", headEnd, preload, script)
	}
	if preload > headEnd || script > headEnd {
		t.Errorf("module script and preload must be discovered in <head> (head=%d preload=%d script=%d)", headEnd, preload, script)
	}
	if preload > script {
		t.Errorf("modulepreload should precede the entrypoint script")
	}

	resp, err = srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	if body := getBody(t, resp); strings.Contains(body, `rel="modulepreload"`) {
		t.Error("issue list preloads detail-page modules it does not use")
	}
}

func TestLayoutReferencesVersionedStaticAssets(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	for _, want := range []string{
		`href="` + staticURL("app.css") + `"`,
		`src="` + staticURL("pagination-transition.js") + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("layout missing versioned asset reference %q", want)
		}
	}
}

func TestStaticAssetsSupportByteRanges(t *testing.T) {
	srv, _ := newTestServer(t)
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/static/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", "bytes=0-9")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 10 {
		t.Fatalf("range body length = %d, want 10", len(body))
	}
	if got := resp.Header.Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-9/") {
		t.Fatalf("Content-Range = %q", got)
	}

}

// toast.js is imported by partial-submit.js (a module import, not a
// <script> tag), so nothing else would catch a missing route.
func TestStaticToastJS(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/static/toast.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("Content-Type = %q, want a JavaScript type", ct)
	}
}

func TestLayoutOptsIntoOSTextScale(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	if body := getBody(t, resp); !strings.Contains(body, `<meta name="text-scale" content="scale">`) {
		t.Error(`layout lacks <meta name="text-scale" content="scale">`)
	}
}

func TestUnknownPathRendersStyled404(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/nonexistent-path")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(body, "Not found") {
		t.Error("expected the styled Not found page")
	}
	if strings.Contains(body, "404 page not found") {
		t.Error("must not render the mux's plaintext 404")
	}
}

func TestIssuesTrailingSlashRendersStyled404(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues/")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(body, "Not found") {
		t.Error("expected the styled Not found page")
	}
}

func TestStaticDirectoryListing404(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/static/")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if !strings.Contains(body, "Not found") {
		t.Error("expected the styled Not found page, not a directory listing")
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if v := resp.Header.Get("X-Content-Type-Options"); v != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", v)
	}
	if v := resp.Header.Get("X-Frame-Options"); v != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", v)
	}
	if v := resp.Header.Get("Referrer-Policy"); v != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", v)
	}

	csp := resp.Header.Get("Content-Security-Policy")
	for _, directive := range []string{
		"default-src 'none'",
		"script-src 'self'", // external /static scripts allowed, inline still blocked
		"style-src 'self'",
		"style-src-attr 'unsafe-inline'", // label badges' style="--label-color"
		"img-src 'self' data:",           // data: is for the favicon
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, directive) {
			t.Errorf("Content-Security-Policy missing %q, got %q", directive, csp)
		}
	}
	if v := resp.Header.Get("Cross-Origin-Opener-Policy"); v != "same-origin-allow-popups" {
		t.Errorf("Cross-Origin-Opener-Policy = %q, want same-origin-allow-popups", v)
	}
	if v := resp.Header.Get("Cross-Origin-Resource-Policy"); v != "same-origin" {
		t.Errorf("Cross-Origin-Resource-Policy = %q, want same-origin", v)
	}
	if v := resp.Header.Get("Permissions-Policy"); v == "" {
		t.Error("Permissions-Policy is not set")
	}
	// Vary must cover the request headers CrossOriginProtection inspects.
	if v := resp.Header.Values("Vary"); !slices.Contains(v, "Sec-Fetch-Site") ||
		!slices.Contains(v, "Origin") {
		t.Errorf("Vary = %v, want Sec-Fetch-Site and Origin", v)
	}
}

// Every page (including the styled error page) shares the layout contract:
// a skip link as the first element in <body>, one focusable-out-of-tab-order
// <main> as its target, one <h1>, and header/nav/footer landmarks.
func TestSkipLinkAndLandmarks(t *testing.T) {
	srv, f := newTestServer(t)
	seedIssues(t, f)

	pages := []struct {
		name string
		path string
	}{
		{"list", "/w/default/issues"},
		{"detail", "/w/default/issues/1"},
		{"new form", "/w/default/issues/new"},
		{"edit form", "/w/default/issues/1/edit"},
		{"delete confirm", "/w/default/issues/1/delete"},
		{"styled 404", "/nonexistent"},
	}
	for _, p := range pages {
		resp, err := srv.Client().Get(srv.URL + p.path)
		if err != nil {
			t.Fatal(err)
		}
		body := getBody(t, resp)
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: status = %d", p.name, resp.StatusCode)
		}
		if !strings.Contains(body, `<a class="skip-link" href="#main-content">Skip to main content</a>`) {
			t.Errorf("%s: missing skip link", p.name)
		}
		// The skip link is the first Tab stop, so it must precede the header.
		if strings.Index(body, `class="skip-link"`) > strings.Index(body, `<header class="site-header"`) {
			t.Errorf("%s: skip link must come before the site header", p.name)
		}
		// The target is focusable (screen magnifiers follow the focus) but
		// stays out of the tab order itself.
		if n := strings.Count(body, `<main class="container main-content" id="main-content" tabindex="-1">`); n != 1 {
			t.Errorf("%s: want exactly one skip-link target main, got %d", p.name, n)
		}
		if n := strings.Count(body, "<h1"); n != 1 {
			t.Errorf("%s: want exactly one h1, got %d", p.name, n)
		}
		for _, want := range []string{`<header class="site-header"`, `aria-label="Main"`, `<footer class="site-footer"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing landmark markup %q", p.name, want)
			}
		}
	}
}

func TestSpeculationRules(t *testing.T) {
	srv, f := newTestServer(t)
	f.addIssue("Speculated target", "body", store.StatusOpen, time.Now())

	resp, err := srv.Client().Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	// The rules are delivered by header (external JSON ruleset), keeping
	// inline <script> out of the markup — CSP script-src 'self' blocks
	// inline scripts and anything not served from /static/.
	if v := resp.Header.Get("Speculation-Rules"); !regexp.MustCompile(`^"/static/speculation-rules\.json\?v=[a-f0-9]{16}"$`).MatchString(v) {
		t.Errorf("Speculation-Rules = %q, want quoted versioned ruleset URL", v)
	}
	// Every <script> must be an external same-origin /static/ file — inline
	// scripts stay blocked by CSP (Go's regexp has no lookahead, so strip
	// allowed tags and make sure nothing is left).
	stripped := regexp.MustCompile(`<script[^>]*src="/static/[a-zA-Z0-9._/-]+\?v=[a-f0-9]+"[^>]*>\s*</script>`).ReplaceAllString(body, "")
	if strings.Contains(stripped, "<script") {
		t.Error("list page must only load same-origin /static scripts, never inline")
	}

	resp2, err := srv.Client().Get(srv.URL + "/w/default/issues/1")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if v := resp2.Header.Get("Speculation-Rules"); v != "" {
		t.Errorf("Speculation-Rules on detail page = %q, want empty (list page only)", v)
	}

	resp3, err := srv.Client().Get(srv.URL + "/static/speculation-rules.json")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if v := resp3.Header.Get("Content-Type"); v != "application/speculationrules+json" {
		t.Errorf("ruleset Content-Type = %q, want application/speculationrules+json", v)
	}
	var rules struct {
		Prefetch []struct {
			Where struct {
				SelectorMatches string `json:"selector_matches"`
			} `json:"where"`
			Eagerness string `json:"eagerness"`
		} `json:"prefetch"`
	}
	if err := json.NewDecoder(resp3.Body).Decode(&rules); err != nil {
		t.Fatalf("ruleset is not valid JSON: %v", err)
	}
	if len(rules.Prefetch) != 1 {
		t.Fatalf("prefetch rules = %d, want 1", len(rules.Prefetch))
	}
	if e := rules.Prefetch[0].Eagerness; e != "moderate" {
		t.Errorf("eagerness = %q, want moderate", e)
	}
	for _, sel := range []string{".issue-list", ".pagination"} {
		if !strings.Contains(rules.Prefetch[0].Where.SelectorMatches, sel) {
			t.Errorf("selector_matches %q lacks %q", rules.Prefetch[0].Where.SelectorMatches, sel)
		}
	}
}

// Pull requests — list state lives in memory so pagination can be tested;
// the remaining PR methods are plain stubs because most web tests mount no repo.
