package feature_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/podhmo/go-classic-mpa-sample/tests"
)

var (
	inertiaTextCallPattern    = regexp.MustCompile(`(?s)text\(\s*(?:shared\.)?messages\s*,(.*?)\)`)
	inertiaMessageKeyPattern  = regexp.MustCompile(`'([A-Z][A-Za-z0-9]*)'`)
	inertiaLocalImportPattern = regexp.MustCompile(`(?s)(?:import|export)\s+(?:type\s+)?(?:[^;'"]*?\s+from\s+)?['"](\.{1,2}/[^'"]+)['"]`)
)

func inertiaMessageKeysInFile(t *testing.T, filename string) map[string]bool {
	t.Helper()

	body, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, call := range inertiaTextCallPattern.FindAllStringSubmatch(string(body), -1) {
		for _, key := range inertiaMessageKeyPattern.FindAllStringSubmatch(call[1], -1) {
			keys[key[1]] = true
		}
	}

	// The static extraction covers literal and ternary keys. Add expansions for
	// the small number of dynamic template keys explicitly as they appear.
	if strings.Contains(string(body), "`Tab${status[0].toUpperCase()}${status.slice(1)}`") {
		keys["TabOpen"] = true
		keys["TabClosed"] = true
		keys["TabAll"] = true
	}
	return keys
}

func inertiaResolveLocalImport(importer, spec string) (string, bool) {
	ext := filepath.Ext(spec)
	if ext != "" && ext != ".ts" && ext != ".tsx" {
		return "", false
	}

	base := filepath.Clean(filepath.Join(filepath.Dir(importer), filepath.FromSlash(spec)))
	candidates := []string{base}
	if ext == "" {
		candidates = []string{
			base + ".tsx",
			base + ".ts",
			filepath.Join(base, "index.tsx"),
			filepath.Join(base, "index.ts"),
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, true
		}
	}
	return "", true
}

func inertiaDependencyFiles(t *testing.T, entry string) []string {
	t.Helper()

	files := []string{}
	seen := map[string]bool{}
	queue := []string{filepath.Clean(entry)}
	for len(queue) > 0 {
		filename := queue[0]
		queue = queue[1:]
		if seen[filename] {
			continue
		}
		seen[filename] = true
		files = append(files, filename)

		body, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		for _, imported := range inertiaLocalImportPattern.FindAllStringSubmatch(string(body), -1) {
			resolved, ok := inertiaResolveLocalImport(filename, imported[1])
			if !ok {
				continue
			}
			if resolved == "" {
				t.Fatalf("%s imports unresolvable local TypeScript module %q", filename, imported[1])
			}
			if !seen[resolved] {
				queue = append(queue, resolved)
			}
		}
	}
	return files
}

func inertiaMessageKeysWithDependencies(t *testing.T, entry string) map[string]bool {
	t.Helper()

	keys := map[string]bool{}
	for _, filename := range inertiaDependencyFiles(t, entry) {
		for key := range inertiaMessageKeysInFile(t, filename) {
			keys[key] = true
		}
	}
	return keys
}

func sortedMessageKeys(keys map[string]bool) []string {
	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	slices.Sort(result)
	return result
}

func inertiaPageMessageKeys(t *testing.T, component string) []string {
	t.Helper()

	filename := filepath.Join("..", "..", "resources", "js", "pages", filepath.FromSlash(component)+".tsx")
	return sortedMessageKeys(inertiaMessageKeysWithDependencies(t, filename))
}

func inertiaSharedMessageKeys(t *testing.T) []string {
	t.Helper()

	keys := map[string]bool{}
	for _, filename := range []string{
		filepath.Join("..", "..", "resources", "js", "layouts", "AppLayout.tsx"),
		filepath.Join("..", "..", "resources", "js", "components", "MarkdownEditor.tsx"),
	} {
		for key := range inertiaMessageKeysWithDependencies(t, filename) {
			keys[key] = true
		}
	}
	return sortedMessageKeys(keys)
}

func TestInertiaMessageKeysWithDependenciesFollowsLocalImports(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"Page.tsx":                  "import {\n  Child\n} from './components/Child';\nexport function Page() { return text(messages, 'ParentKey') }\n",
		"components/Child.tsx":      "import { Grandchild } from './Grandchild';\nexport function Child() { return text(messages, 'ChildKey') + Grandchild() }\n",
		"components/Grandchild.tsx": "export function Grandchild() { return text(messages, 'GrandchildKey') }\n",
	}
	for name, body := range files {
		filename := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	keys := inertiaMessageKeysWithDependencies(t, filepath.Join(dir, "Page.tsx"))
	for _, key := range []string{"ParentKey", "ChildKey", "GrandchildKey"} {
		if !keys[key] {
			t.Errorf("dependency-extracted keys do not include %s: %v", key, sortedMessageKeys(keys))
		}
	}
}

func TestInertiaMessageCatalogCoversReactReferences(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t, laraveltest.SeedOnce("demo"))

	sharedKeys := inertiaSharedMessageKeys(t)
	if len(sharedKeys) == 0 {
		t.Fatal("shared React components have no extracted message keys")
	}
	client.Get("/login").AssertOK().AssertInertia("Auth/Login").
		AssertInertiaMatches(func(props *webtest.JSON) {
			for _, key := range sharedKeys {
				props.Has("messages." + key)
			}
			props.Etc()
		})

	pages := []struct {
		path      string
		component string
	}{
		{"/w/default/issues", "Issues/Index"},
		{"/w/default/issues/1", "Issues/Show"},
		{"/w/default/issues/new", "Issues/Form"},
		{"/login", "Auth/Login"},
		{"/register", "Auth/Register"},
		{"/workspaces", "Workspaces/Index"},
		{"/workspaces/new", "Workspaces/Create"},
		{"/w/default/delete", "Workspaces/Delete"},
	}
	for _, page := range pages {
		t.Run(page.component, func(t *testing.T) {
			res := client.Get(page.path).AssertOK().AssertInertia(page.component)
			keys := inertiaPageMessageKeys(t, page.component)
			if len(keys) == 0 {
				t.Fatalf("%s has no extracted message keys", page.component)
			}
			res.AssertInertiaMatches(func(props *webtest.JSON) {
				for _, key := range keys {
					props.HasAny("messages."+key, "pageMessages."+key)
				}
				props.Etc()
			})
		})
	}
}
