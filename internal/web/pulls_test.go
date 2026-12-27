package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func initTestGitRepo(t *testing.T) *gitrepo.Repo {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-qm", "initial")

	repo, err := gitrepo.Resolve(context.Background(), gitrepo.Options{RepoPath: dir})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if repo == nil {
		t.Fatal("Resolve returned nil for an explicit repo")
	}
	return repo
}

func TestPullsNavStateIsPerHandler(t *testing.T) {
	repo := initTestGitRepo(t)
	f := newFakeStore()
	withRepo := httptest.NewServer(New(fakeDependencies(f), workspaceStoreAdapterFactory(f), WithRepo(repo)))
	t.Cleanup(withRepo.Close)
	withoutRepo := httptest.NewServer(New(fakeDependencies(f), workspaceStoreAdapterFactory(f)))
	t.Cleanup(withoutRepo.Close)

	resp, err := withRepo.Client().Get(withRepo.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repo-backed status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(body, `<a href="/pulls"`) {
		t.Error("repo-backed handler should render the pulls nav link")
	}

	resp, err = withRepo.Client().Get(withRepo.URL + "/pulls")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("direct legacy /pulls status = %d, want 404 after Laravel migration", resp.StatusCode)
	}

	resp, err = withoutRepo.Client().Get(withoutRepo.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	body = getBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repo-less status = %d, want 200", resp.StatusCode)
	}
	if strings.Contains(body, `<a href="/pulls"`) {
		t.Error("repo-less handler should not inherit pulls state from another handler")
	}
}

func TestNavWorkspacePrefersDefaultWorkspace(t *testing.T) {
	f := newFakeStore()
	f.workspaces["aaa"] = &store.Workspace{ID: 99, Slug: "aaa", Name: "aaa"}
	h := &handler{workspaces: f}
	req := httptest.NewRequest(http.MethodGet, "/preview", nil)
	if got := h.navWorkspace(req); got == nil || got.Slug != store.DefaultWorkspaceSlug {
		t.Fatalf("navWorkspace = %+v, want default workspace", got)
	}
}
