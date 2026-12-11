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
	inertiaTextCallPattern   = regexp.MustCompile(`(?s)text\(\s*(?:shared\.)?messages\s*,(.*?)\)`)
	inertiaMessageKeyPattern = regexp.MustCompile(`'([A-Z][A-Za-z0-9]*)'`)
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
	body, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	keys := inertiaMessageKeysInFile(t, filename)

	// The static extraction covers literal and ternary keys. Add expansions for
	// the small number of dynamic template keys explicitly as they appear.
	if strings.Contains(string(body), "`Tab${status[0].toUpperCase()}${status.slice(1)}`") {
		keys["TabOpen"] = true
		keys["TabClosed"] = true
		keys["TabAll"] = true
	}
	return sortedMessageKeys(keys)
}

func inertiaSharedMessageKeys(t *testing.T) []string {
	t.Helper()

	keys := map[string]bool{}
	for _, filename := range []string{
		filepath.Join("..", "..", "resources", "js", "layouts", "AppLayout.tsx"),
		filepath.Join("..", "..", "resources", "js", "components", "MarkdownEditor.tsx"),
	} {
		for key := range inertiaMessageKeysInFile(t, filename) {
			keys[key] = true
		}
	}
	return sortedMessageKeys(keys)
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
