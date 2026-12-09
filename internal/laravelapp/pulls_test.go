package laravelapp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func initPullTestRepo(t *testing.T) *gitrepo.Repo {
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
	run("branch", "feat")

	repo, err := gitrepo.Resolve(context.Background(), gitrepo.Options{RepoPath: dir})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if repo == nil {
		t.Fatal("Resolve returned nil for an explicit repo")
	}
	return repo
}

func newPullExperimentServer(t *testing.T) (*httptest.Server, *store.Store, *gitrepo.Repo) {
	t.Helper()
	repo := initPullTestRepo(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatalf("SeedMasterData: %v", err)
	}

	legacy := legacyweb.New(st, legacyweb.WithAPIToken("test-token"), legacyweb.WithRepo(repo))
	app, err := New(st, legacy, repo, events.NewHub())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})
	return httptest.NewServer(FrontController(app, legacy)), st, repo
}

func pullPost(t *testing.T, client *http.Client, target string, values url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	return res
}

func pullFormValues(token string, values map[string]string) url.Values {
	form := url.Values{"_token": {token}}
	for key, value := range values {
		form.Set(key, value)
	}
	return form
}

func TestPullCreateNormalizesRefsAndPinsHead(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET new status/body = %d/%.200q, want 200", res.StatusCode, body)
	}
	for _, want := range []string{`name="_token"`, `name="base"`, `name="head"`, "main", "feat"} {
		if !strings.Contains(body, want) {
			t.Errorf("new form missing %q", want)
		}
	}
	token := csrfToken(t, body)

	res = pullPost(t, client, srv.URL+"/pulls", url.Values{
		"base":  {"main"},
		"head":  {"feat"},
		"title": {"no token"},
	})
	assertCSRFMismatch(t, res)
	res.Body.Close()

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "main",
		"head":  "feat",
		"title": "first pull",
		"body":  "pull body",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/pulls/1" {
		t.Fatalf("create Location = %q, want /pulls/1", got)
	}

	pr, err := st.GetPullRequest(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetPullRequest: %v", err)
	}
	if pr.BaseRef != "refs/heads/main" || pr.HeadRef != "refs/heads/feat" {
		t.Fatalf("normalized refs = %q/%q", pr.BaseRef, pr.HeadRef)
	}
	pin, err := repo.RevParse(t.Context(), "refs/zatudan/pr/1/head")
	if err != nil {
		t.Fatalf("created pin missing: %v", err)
	}
	if pin != pr.HeadSHA {
		t.Fatalf("pin = %q, want head SHA %q", pin, pr.HeadSHA)
	}
}

func TestPullCreateRejectsSameRefAndDuplicateOpenPair(t *testing.T) {
	srv, _, _ := newPullExperimentServer(t)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "main",
		"head":  "main",
		"title": "same refs",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("same-ref status = %d, want 422", res.StatusCode)
	}

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "main",
		"head":  "feat",
		"title": "first pair",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("first pair status = %d, want 303", res.StatusCode)
	}
	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "main",
		"head":  "feat",
		"title": "duplicate pair",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate pair status = %d, want 409", res.StatusCode)
	}
}

func TestPullCreateValidationAndRefErrors(t *testing.T) {
	srv, _, _ := newPullExperimentServer(t)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base": "main",
		"head": "feat",
		"body": "missing title",
	}))
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid create status = %d, want redirect-back 302", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != srv.URL+"/pulls/new" {
		t.Fatalf("invalid create Location = %q, want %s/pulls/new", got, srv.URL)
	}
	res.Body.Close()

	res, err = client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Title is required") || !strings.Contains(body, "missing title") {
		t.Errorf("validation re-render missing error/old input")
	}

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "main",
		"head":  "missing-branch",
		"title": "bad refs",
	}))
	if res.StatusCode != http.StatusFound {
		t.Fatalf("bad refs status = %d, want redirect-back 302", res.StatusCode)
	}
	res.Body.Close()
	res, err = client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Base and head must name existing refs or commits.") {
		t.Errorf("bad refs re-render missing refs error: %.300q", body)
	}
}

func TestPullCreatePartialPostUses422FormAndRedirectFragment(t *testing.T) {
	srv, st, _ := newPullExperimentServer(t)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/pulls", strings.NewReader(pullFormValues(token, map[string]string{
		"base":      "main",
		"head":      "feat",
		"body":      "invalid partial",
		"draft_key": "pull:new:body",
	}).Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Partial", "1")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status/body = %d/%.200q, want 422", res.StatusCode, body)
	}
	if strings.Contains(body, "<header") {
		t.Errorf("422 partial response includes the page layout")
	}
	if !strings.Contains(body, `name="title"`) || !strings.Contains(body, "invalid partial") {
		t.Errorf("422 partial form does not preserve old input: %.500q", body)
	}

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":      "main",
		"head":      "feat",
		"title":     "partial pull",
		"draft_key": "pull:new:body",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("plain create status = %d, want 303", res.StatusCode)
	}

	req, err = http.NewRequest(http.MethodPost, srv.URL+"/pulls", strings.NewReader(pullFormValues(token, map[string]string{
		"base":      "main",
		"head":      "feat",
		"title":     "different head",
		"draft_key": "pull:new:body",
	}).Encode()))
	if err != nil {
		t.Fatal(err)
	}
	// A second open PR for the same pair is rejected; close the first row
	// directly before exercising the successful partial redirect.
	if err := st.ClosePullRequest(t.Context(), 1, "", ""); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Partial", "1")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial success status/body = %d/%.200q, want 200", res.StatusCode, body)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="pull-form-content" data-partial-redirect="/pulls/2"`) {
		t.Fatalf("partial success must start with redirect fragment: %.160q", body)
	}
}

func TestPullListFilterAndPagination(t *testing.T) {
	srv, st, _ := newPullExperimentServer(t)
	for i := range 21 {
		_, err := st.CreatePullRequest(t.Context(), store.PRInput{
			BaseRef: "refs/heads/main",
			HeadRef: fmt.Sprintf("refs/heads/topic-%02d", i),
			BaseSHA: "base",
			HeadSHA: "head",
			Title:   fmt.Sprintf("topic %02d", i),
		}, 0, nil)
		if err != nil {
			t.Fatalf("CreatePullRequest %d: %v", i, err)
		}
	}

	res, err := srv.Client().Get(srv.URL + "/pulls?status=all&sort=oldest&page=999")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list status/body = %d/%.200q, want 200", res.StatusCode, body)
	}
	if !strings.Contains(body, "topic 20") || strings.Contains(body, "topic 00") {
		t.Errorf("out-of-range page should clamp to the oldest-sort last page")
	}
	if !strings.Contains(body, `Page 2 of 2`) {
		t.Errorf("pager missing last-page marker: %.300q", body)
	}

	res, err = srv.Client().Get(srv.URL + "/pulls?status=all&q=topic+05")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "topic 05") || strings.Contains(body, "topic 06") {
		t.Errorf("filtered list did not isolate topic 05")
	}

	res, err = srv.Client().Get(srv.URL + "/pulls?status=bogus")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown status filter = %d, want 404", res.StatusCode)
	}
}

func TestPullEditValidationAndVersionConflict(t *testing.T) {
	srv, st, _ := newPullExperimentServer(t)
	client := experimentClient(t)
	id, err := st.CreatePullRequest(t.Context(), store.PRInput{
		BaseRef: "refs/heads/main",
		HeadRef: "refs/heads/feat",
		BaseSHA: "base",
		HeadSHA: "head",
		Title:   "before",
		Body:    "before body",
	}, 0, nil)
	if err != nil {
		t.Fatalf("CreatePullRequest: %v", err)
	}

	res, err := client.Get(fmt.Sprintf("%s/pulls/%d/edit", srv.URL, id))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET edit status/body = %d/%.200q, want 200", res.StatusCode, body)
	}
	token := csrfToken(t, body)
	if !strings.Contains(body, `name="version" value="1"`) {
		t.Errorf("edit form missing expected version")
	}

	res = pullPost(t, client, fmt.Sprintf("%s/pulls/%d/edit", srv.URL, id), pullFormValues(token, map[string]string{
		"title":   "after",
		"body":    "after body",
		"version": "1",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("update status = %d, want 303", res.StatusCode)
	}
	pr, err := st.GetPullRequest(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Title != "after" || pr.Body != "after body" || pr.Version != 2 {
		t.Fatalf("updated PR = title %q body %q version %d", pr.Title, pr.Body, pr.Version)
	}

	res = pullPost(t, client, fmt.Sprintf("%s/pulls/%d/edit", srv.URL, id), pullFormValues(token, map[string]string{
		"title":   "stale",
		"body":    "stale body",
		"version": "1",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale update status = %d, want 409", res.StatusCode)
	}
}
