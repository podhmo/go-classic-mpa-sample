package routes

import (
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/routing"
)

func TestResourceRouteNames(t *testing.T) {
	router := routing.New()
	Web(router, &config.Config{})
	if _, err := router.Handler(); err != nil {
		t.Fatalf("build route handler: %v", err)
	}

	for name, wantURI := range map[string]string{
		"workspaces.fragments.list":  "/workspaces/fragments/list",
		"issues.index":               "/w/{workspace}/issues",
		"issues.comments.update":     "/w/{workspace}/issues/{id}/comments/{cid}/edit",
		"discussions.threads.hide":   "/w/{workspace}/discussions/{id}/threads/{tid}/hide",
		"discussions.replies.unhide": "/w/{workspace}/discussions/{id}/threads/{tid}/comments/{cid}/unhide",
		"labels.archive":             "/w/{workspace}/labels/{id}/archive",
		"pulls.comments.update":      "/pulls/{id}/comments/{cid}/edit",
		"pulls.merge.store":          "/pulls/{id}/merge",
	} {
		route, ok := router.Lookup(name)
		if !ok {
			t.Errorf("route %s missing", name)
			continue
		}
		if route.URI != wantURI {
			t.Errorf("route %s URI = %q, want %q", name, route.URI, wantURI)
		}
	}
}
