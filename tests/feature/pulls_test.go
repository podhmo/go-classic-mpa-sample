package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

// pullFixture is the test-only production fixture owner for the custom pull
// harness. Its methods intentionally mirror the small slice of the frozen
// store contract these tests use, but every operation goes through production
// actions/models on the same database as the server.
type pullFixture struct {
	database *bootstrap.Database
}

func newPullFixture(database *bootstrap.Database) *pullFixture {
	return &pullFixture{database: database}
}

func (f *pullFixture) ctx(ctx context.Context) context.Context {
	return f.database.DB.Context(ctx)
}

func (f *pullFixture) ListChanges(ctx context.Context, after int64) ([]liveupdates.Change, error) {
	return actions.ListChanges(f.ctx(ctx), after)
}

func (f *pullFixture) GetPullRequest(ctx context.Context, id int64) (*models.PullRequest, error) {
	pull, err := model.Find[models.PullRequest](f.ctx(ctx), id)
	if err != nil {
		return nil, err
	}
	return &pull, nil
}

func (f *pullFixture) CreatePullRequest(ctx context.Context, in actions.PullInput, authorID int64, pin func(int64) error) (int64, error) {
	return actions.CreatePull(f.ctx(ctx), in, authorID, pin)
}

func (f *pullFixture) ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error {
	return actions.ClosePullRecord(f.ctx(ctx), id, headSHA, mergeBaseSHA)
}

func (f *pullFixture) CreatePRComment(ctx context.Context, prID int64, in actions.PullCommentInput, authorID int64) (int64, error) {
	comment, err := actions.CreatePRComment(f.ctx(ctx), prID, in, authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (f *pullFixture) ListPRComments(ctx context.Context, prID int64) ([]*models.PullComment, error) {
	return pullload.ListComments(f.ctx(ctx), prID)
}

func (f *pullFixture) ReserveMerge(ctx context.Context, id int64) (int64, error) {
	return actions.ReservePullMerge(f.ctx(ctx), id)
}

func (f *pullFixture) ReleaseMerge(ctx context.Context, id int64, token int64) error {
	return actions.ReleasePullMerge(f.ctx(ctx), id, token)
}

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
	run("checkout", "-q", "feat")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt", "b.txt")
	run("commit", "-qm", "feature change")
	run("checkout", "-q", "main")

	repo, err := gitrepo.Resolve(context.Background(), gitrepo.Options{RepoPath: dir})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if repo == nil {
		t.Fatal("Resolve returned nil for an explicit repo")
	}
	return repo
}

func newPullExperimentServer(t *testing.T) (*httptest.Server, *pullFixture, *gitrepo.Repo) {
	t.Helper()
	srv, st, repo, _ := newPullExperimentServerWithHub(t)
	return srv, st, repo
}

func newPullExperimentServerWithHub(t *testing.T) (*httptest.Server, *pullFixture, *gitrepo.Repo, *liveupdates.Hub) {
	t.Helper()
	repo := initPullTestRepo(t)
	database, err := bootstrap.OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	databaseOwnedByApp := false
	t.Cleanup(func() {
		if databaseOwnedByApp {
			return
		}
		_ = database.Close()
	})
	if err := seeders.EnsureMasterData(database.DB.Context(t.Context())); err != nil {
		t.Fatalf("EnsureMasterData: %v", err)
	}
	server, err := bootstrap.NewServer(bootstrap.ServerDependencies{
		Database: database,
		Repo:     repo,
		APIToken: "test-token",
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	databaseOwnedByApp = true
	t.Cleanup(func() {
		if err := server.App.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})
	hub := applicationHub(t, server.App)
	srv := httptest.NewServer(server.Handler)
	t.Cleanup(srv.Close)
	return srv, newPullFixture(database), repo, hub
}

func newPullExperimentServerForRepo(t *testing.T, repo *gitrepo.Repo, pullRepo gitrepo.PullOperations) (*httptest.Server, *pullFixture, *gitrepo.Repo, *liveupdates.Hub) {
	t.Helper()
	database, err := bootstrap.OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := seeders.EnsureMasterData(database.DB.Context(t.Context())); err != nil {
		t.Fatalf("EnsureMasterData: %v", err)
	}

	legacy := fallback.NotFoundHandler(pullRepo != nil)
	infrastructure := bootstrap.MountAPI(legacy, api.NewLaravel("test-token", repo, database.DB), true)
	app, err := bootstrap.NewComparisonWithDatabase(infrastructure, pullRepo, database)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})
	hub := applicationHub(t, app)
	srv := httptest.NewServer(bootstrap.FrontController(app, infrastructure))
	t.Cleanup(srv.Close)
	return srv, newPullFixture(database), repo, hub
}

func pullPost(t *testing.T, client *http.Client, target string, values url.Values) *http.Response {
	t.Helper()
	return pullPostWithHeaders(t, client, target, values, nil)
}

func pullPostWithHeaders(t *testing.T, client *http.Client, target string, values url.Values, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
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

	changesBefore, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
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
	if pr.Version != 1 {
		t.Fatalf("created PR version = %d, want schema default 1", pr.Version)
	}
	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != len(changesBefore)+1 {
		t.Fatalf("create changes = %+v, want one more than before %+v", changes, changesBefore)
	}
	last := changes[len(changes)-1]
	if last.Topic != liveupdates.PullsTopic || last.Kind != liveupdates.KindNew || last.Target != pr.ID {
		t.Errorf("last create change = %+v, want pulls/new for %d", last, pr.ID)
	}
	pin, err := repo.RevParse(t.Context(), "refs/zatudan/pr/1/head")
	if err != nil {
		t.Fatalf("created pin missing: %v", err)
	}
	if pin != pr.HeadSHAValue() {
		t.Fatalf("pin = %q, want head SHA %q", pin, pr.HeadSHAValue())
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
		"base":  "refs/heads/main",
		"head":  "refs/heads/main",
		"title": "same refs",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("same-ref status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Base and head must be different refs.") {
		t.Errorf("same-ref re-render missing inline refs error: %.300q", body)
	}

	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "refs/heads/main",
		"head":  "refs/heads/feat",
		"title": "first pair",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("first pair status = %d, want 303", res.StatusCode)
	}
	res = pullPost(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "refs/heads/main",
		"head":  "refs/heads/feat",
		"title": "duplicate pair",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("duplicate pair status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(srv.URL + "/pulls/new")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "An open pull request for the same base and head already exists.") {
		t.Errorf("duplicate re-render missing inline refs error: %.300q", body)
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
		"base": "refs/heads/main",
		"head": "refs/heads/feat",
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
	headSelect := regexp.MustCompile(`(?s)<select id="f-head".*?</select>`).FindString(body)
	if headSelect == "" {
		t.Fatalf("validation re-render missing head select")
	}
	if got := strings.Count(headSelect, " selected"); got != 1 {
		t.Fatalf("validation re-render selected head count = %d, want 1: %s", got, headSelect)
	}
	if !strings.Contains(headSelect, `<option value="refs/heads/feat" selected>`) {
		t.Errorf("validation re-render did not keep the submitted head selected: %s", headSelect)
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
		_, err := st.CreatePullRequest(t.Context(), actions.PullInput{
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

	res, err = srv.Client().Get(srv.URL + "/pulls?sort=bogus&page=abc")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "topic 20") || strings.Contains(body, "topic 00") {
		t.Fatalf("invalid optional sort/page should fall back to newest first page: status=%d body=%.200q", res.StatusCode, body)
	}

	res, err = srv.Client().Get(srv.URL + "/pulls?status=all&q=+topic+05+")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "topic 05") || strings.Contains(body, "topic 06") {
		t.Errorf("middleware-trimmed filtered list did not isolate topic 05")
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
	id, err := st.CreatePullRequest(t.Context(), actions.PullInput{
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

func seedOpenPull(t *testing.T, st *pullFixture, repo *gitrepo.Repo) *models.PullRequest {
	t.Helper()
	return seedOpenPullRefs(t, st, repo, "refs/heads/feat", "detail pull")
}

func seedOpenPullRefs(t *testing.T, st *pullFixture, repo *gitrepo.Repo, headRef, title string) *models.PullRequest {
	t.Helper()
	baseSHA, headSHA, err := repo.RevParsePair(t.Context(), "refs/heads/main", headRef)
	if err != nil {
		t.Fatalf("RevParsePair: %v", err)
	}
	id, err := st.CreatePullRequest(t.Context(), actions.PullInput{
		BaseRef: "refs/heads/main",
		HeadRef: headRef,
		BaseSHA: baseSHA,
		HeadSHA: headSHA,
		Title:   title,
		Body:    "detail body",
	}, 0, nil)
	if err != nil {
		t.Fatalf("CreatePullRequest: %v", err)
	}
	pr, err := st.GetPullRequest(t.Context(), id)
	if err != nil {
		t.Fatalf("GetPullRequest: %v", err)
	}
	return pr
}

func TestPullDetailShowsLiveGitStateAndPinWarning(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("detail status/body = %d/%.200q, want 200", res.StatusCode, body)
	}
	for _, want := range []string{
		"detail pull",
		"feature change",
		"This branch can be merged cleanly.",
		"The protective head pin is missing or stale",
		`data-live-kind="pr"`,
		`action="/pulls/1/comments"`,
		`name="_token"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail body missing %q", want)
		}
	}
}

func TestPullArticleAndCommentsFragments(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	commentID, err := st.CreatePRComment(t.Context(), pr.ID, actions.PullCommentInput{Body: "fragment comment"}, 0)
	if err != nil {
		t.Fatalf("CreatePRComment: %v", err)
	}
	client := experimentClient(t)

	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/article", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("article fragment status/body = %d/%.200q", res.StatusCode, body)
	}
	for _, want := range []string{"<article", "feature change", "merge-clean", "pin is missing or stale"} {
		if !strings.Contains(body, want) {
			t.Errorf("article fragment missing %q", want)
		}
	}
	if strings.Contains(body, "<html") {
		t.Error("article fragment contains a full HTML document")
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/comments", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("comments fragment status/body = %d/%.200q", res.StatusCode, body)
	}
	for _, want := range []string{"id=\"pr-meta\"", fmt.Sprintf("id=\"comment-%d\"", commentID), "fragment comment", `name="_token"`} {
		if !strings.Contains(body, want) {
			t.Errorf("comments fragment missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/comments?ids=%d", pr.ID, commentID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, fmt.Sprintf("id=\"comment-%d\"", commentID)) {
		t.Errorf("ids fragment missing selected comment: %.200q", body)
	}
	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/comments?ids=999", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if strings.Contains(body, fmt.Sprintf("id=\"comment-%d\"", commentID)) {
		t.Errorf("ids fragment included an unselected comment: %.200q", body)
	}
	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/comments?ids=bad", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad ids status = %d, want 400", res.StatusCode)
	}
}

func TestPullCommentEditAndDeleteModerationFlow(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	commentID, err := st.CreatePRComment(t.Context(), pr.ID, actions.PullCommentInput{Body: "before edit"}, 0)
	if err != nil {
		t.Fatalf("CreatePRComment: %v", err)
	}
	client := experimentClient(t)

	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/comments/%d/edit", pr.ID, commentID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "before edit") || !strings.Contains(body, `name="version"`) {
		t.Fatalf("edit status/body = %d/%.200q", res.StatusCode, body)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/edit", pr.ID, commentID), pullFormValues(token, map[string]string{
		"body":    "after edit",
		"version": "1",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("update status = %d, want 303", res.StatusCode)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Body != "after edit" || !comments[0].Edited() {
		t.Fatalf("comments after edit = %+v", comments)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/edit", pr.ID, commentID), pullFormValues(token, map[string]string{
		"body":    "stale edit",
		"version": "1",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale update status = %d, want 409", res.StatusCode)
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/comments/%d/delete", pr.ID, commentID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "after edit") {
		t.Fatalf("delete confirm status/body = %d/%.200q", res.StatusCode, body)
	}
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/delete", pr.ID, commentID), pullFormValues(token, nil))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", res.StatusCode)
	}
	comments, err = st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 0 {
		t.Fatalf("comments after delete = %+v", comments)
	}
}

func TestPullCommentHidePartialAndUnhideNoJS(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	commentID, err := st.CreatePRComment(t.Context(), pr.ID, actions.PullCommentInput{Body: "hide me"}, 0)
	if err != nil {
		t.Fatalf("CreatePRComment: %v", err)
	}
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/hide", pr.ID, commentID), url.Values{"reason": {"spam"}}, map[string]string{"X-Partial": "1"})
	assertCSRFMismatch(t, res)
	res.Body.Close()

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/hide", pr.ID, commentID), pullFormValues(token, map[string]string{
		"reason": "not-a-reason",
	}), map[string]string{"X-Partial": "1"})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid hide status = %d, want 400", res.StatusCode)
	}

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/hide", pr.ID, commentID), pullFormValues(token, map[string]string{
		"reason": "spam",
	}), map[string]string{"X-Partial": "1"})
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial hide status/body = %d/%.200q", res.StatusCode, body)
	}
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "<li") || !strings.Contains(trimmed, "comment-hidden") || !strings.Contains(trimmed, `name="_token"`) {
		t.Fatalf("partial hide fragment mismatch: %.300q", trimmed)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments/%d/unhide", pr.ID, commentID), pullFormValues(token, nil))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("unhide status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, commentID); got != want {
		t.Fatalf("unhide Location = %q, want %q", got, want)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Hidden() {
		t.Fatalf("comments after unhide = %+v", comments)
	}
}

func TestPullDetailEventsUsesLaravelEventStream(t *testing.T) {
	srv, st, repo, hub := newPullExperimentServerWithHub(t)
	pr := seedOpenPull(t, st, repo)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+fmt.Sprintf("/pulls/%d/events", pr.ID), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events status/content-type = %d/%q", res.StatusCode, res.Header.Get("Content-Type"))
	}

	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(liveupdates.Change{Topic: liveupdates.PullRequestTopic(pr.ID), Kind: liveupdates.KindComment, Target: 99})
	select {
	case frame := <-frames:
		for _, want := range []string{"event: comment\n", `data: {"seq":1,"kind":"comment","target":99,"parent":0}`, "id: 1\n"} {
			if !strings.Contains(frame, want) {
				t.Fatalf("frame missing %q: %q", want, frame)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pull event")
	}
}

func TestLegacyPullCommentCreateAcceptsLaravelDetailForm(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "created through legacy boundary",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("legacy create status = %d, want 303", res.StatusCode)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Body != "created through legacy boundary" {
		t.Fatalf("comments after legacy create = %+v", comments)
	}

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "partial through legacy boundary",
	}), map[string]string{"X-Partial": "1"})
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "partial through legacy boundary") {
		t.Fatalf("legacy partial create status/body = %d/%.200q", res.StatusCode, body)
	}
}

func TestPullFilesShowsDiffAndOpenLineCommentForm(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("files status/body = %d/%.200q", res.StatusCode, body)
	}
	for _, want := range []string{
		"a.txt",
		"b.txt",
		"diff-add",
		"diff-del",
		`id="f-a-2etxt-L1-left"`,
		`#f-a-2etxt-L1-left`,
		"one changed",
		"two",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("files body missing %q", want)
		}
	}
	if strings.Contains(body, `class="line-comment-form`) {
		t.Error("files page rendered a line comment form without an open-row query")
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files?path=a.txt&line=1&side=bogus", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if strings.Contains(body, `class="line-comment-form`) {
		t.Error("files page rendered a line comment form for an invalid side query")
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files?path=a.txt&line=1&side=left", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("open files status/body = %d/%.200q", res.StatusCode, body)
	}
	if strings.Count(body, `class="line-comment-form`) != 1 {
		pos := strings.Index(body, `id="f-a-2etxt-L1-left"`)
		if pos < 0 {
			pos = 0
		}
		t.Fatalf("open line form count = %d, want 1: %.1500q", strings.Count(body, `class="line-comment-form`), body[pos:])
	}
	for _, want := range []string{`name="_token"`, `name="path" value="a.txt"`, `name="line" value="1"`, `name="side" value="left"`, `name="back" value="files"`} {
		if !strings.Contains(body, want) {
			t.Errorf("open line form missing %q", want)
		}
	}
}

func TestPullCommentCreatePlainPartialNoJSAndCSRF(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), url.Values{"body": {"missing token"}})
	assertCSRFMismatch(t, res)
	res.Body.Close()

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "",
	}), map[string]string{"X-Partial": "1"})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("empty partial create status/body = %d/%.200q", res.StatusCode, body)
	}
	if !strings.Contains(body, `<form method="post" action="/pulls/1/comments"`) || !strings.Contains(body, "required") {
		t.Errorf("empty partial create did not return the form fragment: %.200q", body)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 0 {
		t.Fatalf("empty validation created comments: %+v", comments)
	}

	res = pullPostWithHeaders(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "plain partial",
	}), map[string]string{"X-Partial": "1"})
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial create status/body = %d/%.200q", res.StatusCode, body)
	}
	for _, want := range []string{"id=\"pr-meta\"", "plain partial", `name="_token"`} {
		if !strings.Contains(body, want) {
			t.Errorf("partial append missing %q", want)
		}
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "plain no-js",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("no-js create status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/pulls/%d#comment-2", pr.ID); got != want {
		t.Fatalf("no-js create Location = %q, want %q", got, want)
	}
	comments, err = st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 2 || comments[0].Body != "plain partial" || comments[1].Body != "plain no-js" {
		t.Fatalf("comments after create = %+v", comments)
	}
	if comments[0].Version != 1 || comments[1].Version != 1 {
		t.Fatalf("created comment versions = %d, %d, want schema default 1", comments[0].Version, comments[1].Version)
	}
	updated, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.UpdatedAt.After(pr.UpdatedAt) {
		t.Fatalf("pull updated_at did not advance: before %v after %v", pr.UpdatedAt, updated.UpdatedAt)
	}
}

func TestPullCommentCreateAnchoredValidationAndSnippet(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files?path=a.txt&line=1&side=left", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "bad line",
		"path": "a.txt",
		"line": "abc",
		"side": "left",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad line status = %d, want 400", res.StatusCode)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "outside diff",
		"path": "README.md",
		"line": "1",
		"side": "right",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("outside diff status = %d, want 422", res.StatusCode)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "left side anchor",
		"path": "a.txt",
		"line": "1",
		"side": "left",
		"back": "files",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("left anchor status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/pulls/%d/files#comment-1", pr.ID); got != want {
		t.Fatalf("left anchor Location = %q, want %q", got, want)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "right side anchor",
		"path": "b.txt",
		"line": "1",
		"side": "right",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("right anchor status = %d, want 303", res.StatusCode)
	}

	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 2 {
		t.Fatalf("anchored comments = %+v", comments)
	}
	left, right := comments[0], comments[1]
	headSHA, err := repo.RevParse(t.Context(), pr.HeadRef)
	if err != nil {
		t.Fatal(err)
	}
	if left.PathValue() != "a.txt" || left.LineValue() != 1 || left.Side != "left" || left.AnchorSHAValue() != headSHA {
		t.Fatalf("left anchor = %+v, head %q", left, headSHA)
	}
	if !strings.Contains(left.DiffSnippetValue(), "one") || strings.Contains(left.DiffSnippetValue(), "one changed") {
		t.Fatalf("left snippet = %q, want merge-base blob", left.DiffSnippetValue())
	}
	if right.PathValue() != "b.txt" || right.Side != "right" || right.AnchorSHAValue() != headSHA || !strings.Contains(right.DiffSnippetValue(), "two") {
		t.Fatalf("right anchor = %+v, head %q", right, headSHA)
	}
}

func TestPullLineCommentPreservesPathEdgeWhitespace(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	path := "space.txt "
	runPullGit(t, repo, "checkout", "-qb", "whitespace", "main")
	if err := os.WriteFile(filepath.Join(repo.Dir, path), []byte("edge whitespace\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runPullGit(t, repo, "add", path)
	runPullGit(t, repo, "commit", "-qm", "add edge whitespace path")
	runPullGit(t, repo, "checkout", "-q", "main")
	pr := seedOpenPullRefs(t, st, repo, "refs/heads/whitespace", "whitespace path pull")
	client := experimentClient(t)

	q := url.Values{"path": {path}, "line": {"1"}, "side": {"right"}}
	res, err := client.Get(fmt.Sprintf("%s/pulls/%d/files?%s", srv.URL, pr.ID, q.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("edge whitespace files status/body = %d/%.200q", res.StatusCode, body)
	}
	if !strings.Contains(body, `name="path" value="space.txt "`) {
		t.Fatalf("open line form does not preserve exact path: %.1000q", body)
	}
	token := csrfToken(t, body)

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "edge whitespace anchor",
		"path": path,
		"line": "1",
		"side": "right",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edge whitespace anchor status = %d, want 303", res.StatusCode)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].PathValue() != path {
		t.Fatalf("edge whitespace comments = %+v", comments)
	}
}

func TestPullFilesRenameAndLeftAnchorUseOldPath(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo.Dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo.Dir, "c.txt"), []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "c.txt")
	run("commit", "-qm", "add rename base")
	run("checkout", "-qb", "rename", "main")
	run("mv", "c.txt", "renamed.txt")
	if err := os.WriteFile(filepath.Join(repo.Dir, "renamed.txt"), []byte("one\ntwo renamed\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "renamed.txt")
	run("commit", "-qm", "rename c")
	run("checkout", "-q", "main")

	pr := seedOpenPullRefs(t, st, repo, "refs/heads/rename", "rename pull")
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("rename files status/body = %d/%.200q", res.StatusCode, body)
	}
	if !strings.Contains(body, "c.txt → renamed.txt") {
		t.Fatalf("rename files body lacks rename header: %.500q", body)
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/files?path=c.txt&line=2&side=left", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/comments", pr.ID), pullFormValues(token, map[string]string{
		"body": "rename left anchor",
		"path": "c.txt",
		"line": "2",
		"side": "left",
	}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("rename left anchor status = %d, want 303", res.StatusCode)
	}
	comments, err := st.ListPRComments(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].PathValue() != "c.txt" || comments[0].Side != "left" || !strings.Contains(comments[0].DiffSnippetValue(), "one") {
		t.Fatalf("rename left comments = %+v", comments)
	}
}

func runPullGit(t *testing.T, repo *gitrepo.Repo, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo.Dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func pullCSRFToken(t *testing.T, client *http.Client, url string) string {
	t.Helper()
	res, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	return csrfToken(t, readBody(t, res))
}

func TestPullStatusCloseReopenAndCSRF(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d", pr.ID))

	res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), url.Values{"status": {"closed"}})
	assertCSRFMismatch(t, res)
	res.Body.Close()

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "closed"}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close status = %d, want 303", res.StatusCode)
	}
	closed, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	headSHA, err := repo.RevParse(t.Context(), pr.HeadRef)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != models.PullStatusClosed || closed.HeadSHAValue() != headSHA || closed.MergeBaseSHAValue() == "" {
		t.Fatalf("closed pull = %+v, head %q", closed, headSHA)
	}
	pinSHA, err := repo.RevParse(t.Context(), gitrepo.PinRef(pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	if pinSHA != headSHA {
		t.Fatalf("close pin = %q, want head %q", pinSHA, headSHA)
	}
	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/fragments/article", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "Closed") || strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatalf("closed article fragment status/body = %d/%.300q", res.StatusCode, body)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "closed"}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("repeated close status = %d, want 409", res.StatusCode)
	}
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "open"}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reopen status = %d, want 303", res.StatusCode)
	}
	reopened, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Open() {
		t.Fatalf("reopened pull status = %q", reopened.Status)
	}
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "wat"}))
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown status = %d, want 400", res.StatusCode)
	}
}

func TestPullRepairPinRestoresMissingAndStalePin(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d", pr.ID))

	runPullGit(t, repo, "update-ref", "-d", gitrepo.PinRef(pr.ID))
	res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/repair-pin", pr.ID), pullFormValues(token, nil))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("repair missing pin status = %d, want 303", res.StatusCode)
	}
	headSHA, err := repo.RevParse(t.Context(), pr.HeadRef)
	if err != nil {
		t.Fatal(err)
	}
	pinSHA, err := repo.RevParse(t.Context(), gitrepo.PinRef(pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	if pinSHA != headSHA {
		t.Fatalf("repaired open pin = %q, want head %q", pinSHA, headSHA)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "closed"}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close before stale repair status = %d, want 303", res.StatusCode)
	}
	baseSHA, err := repo.RevParse(t.Context(), pr.BaseRef)
	if err != nil {
		t.Fatal(err)
	}
	runPullGit(t, repo, "update-ref", gitrepo.PinRef(pr.ID), baseSHA)
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/repair-pin", pr.ID), pullFormValues(token, nil))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("repair stale pin status = %d, want 303", res.StatusCode)
	}
	pinSHA, err = repo.RevParse(t.Context(), gitrepo.PinRef(pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	if pinSHA != headSHA {
		t.Fatalf("repaired closed pin = %q, want head %q", pinSHA, headSHA)
	}
}

func TestPullMergeFormAndSuccessfulSquashMerge(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	res, err := client.Get(srv.URL + fmt.Sprintf("/pulls/%d/merge", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("merge form status/body = %d/%.300q", res.StatusCode, body)
	}
	for _, want := range []string{"This branch can be merged cleanly", `name="_token"`, `value="merge"`, `value="squash"`, `value="rebase"`} {
		if !strings.Contains(body, want) {
			t.Errorf("merge form missing %q", want)
		}
	}
	token := csrfToken(t, body)

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "squash"}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("merge status = %d, want 303", res.StatusCode)
	}
	merged, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Status != models.PullStatusMerged || merged.MergeSHAValue() == "" || merged.MergeMethodValue() != "squash" || merged.HeadSHAValue() == "" || merged.MergeBaseSHAValue() == "" {
		t.Fatalf("merged pull = %+v", merged)
	}
	pinSHA, err := repo.RevParse(t.Context(), gitrepo.PinRef(pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	if pinSHA != merged.HeadSHAValue() {
		t.Fatalf("merge pin = %q, want head %q", pinSHA, merged.HeadSHAValue())
	}
	mainSHA, err := repo.RevParse(t.Context(), pr.BaseRef)
	if err != nil {
		t.Fatal(err)
	}
	if mainSHA != merged.MergeSHAValue() {
		t.Fatalf("base SHA = %q, want merge SHA %q", mainSHA, merged.MergeSHAValue())
	}
}

func TestPullMergeConflictAndDirtyWorktreeReRender(t *testing.T) {
	t.Run("conflict", func(t *testing.T) {
		srv, st, repo := newPullExperimentServer(t)
		pr := seedOpenPull(t, st, repo)
		if err := os.WriteFile(filepath.Join(repo.Dir, "a.txt"), []byte("main changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runPullGit(t, repo, "add", "a.txt")
		runPullGit(t, repo, "commit", "-qm", "main conflicting change")
		client := experimentClient(t)
		token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d", pr.ID))

		res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "merge"}))
		body := readBody(t, res)
		if res.StatusCode != http.StatusConflict {
			t.Fatalf("conflict merge status/body = %d/%.300q", res.StatusCode, body)
		}
		if !strings.Contains(body, "The branches conflict") || !strings.Contains(body, "a.txt") {
			t.Errorf("conflict re-render missing error: %.500q", body)
		}
		got, err := st.GetPullRequest(t.Context(), pr.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Open() {
			t.Fatalf("conflict merge changed status to %q", got.Status)
		}
		releaseToken, err := st.ReserveMerge(t.Context(), pr.ID)
		if err != nil {
			t.Fatalf("conflict merge did not release reservation: %v", err)
		}
		if err := st.ReleaseMerge(t.Context(), pr.ID, releaseToken); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("dirty worktree", func(t *testing.T) {
		srv, st, repo := newPullExperimentServer(t)
		pr := seedOpenPull(t, st, repo)
		client := experimentClient(t)
		token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID))
		if err := os.WriteFile(filepath.Join(repo.Dir, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "merge"}))
		body := readBody(t, res)
		if res.StatusCode != http.StatusConflict {
			t.Fatalf("dirty merge status/body = %d/%.300q", res.StatusCode, body)
		}
		if !strings.Contains(body, "worktree") {
			t.Errorf("dirty re-render missing error: %.500q", body)
		}
		got, err := st.GetPullRequest(t.Context(), pr.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Open() {
			t.Fatalf("dirty merge changed status to %q", got.Status)
		}
		releaseToken, err := st.ReserveMerge(t.Context(), pr.ID)
		if err != nil {
			t.Fatalf("dirty merge did not release reservation: %v", err)
		}
		if err := st.ReleaseMerge(t.Context(), pr.ID, releaseToken); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPullMergeValidationAndReservationConflict(t *testing.T) {
	srv, st, repo := newPullExperimentServer(t)
	pr := seedOpenPull(t, st, repo)
	client := experimentClient(t)
	token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID))

	res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "octopus"}))
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown merge method status = %d, want 400", res.StatusCode)
	}

	mergeToken, err := st.ReserveMerge(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "merge"}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("reserved merge status = %d, want 409", res.StatusCode)
	}
	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "closed"}))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("close during reservation status = %d, want 409", res.StatusCode)
	}
	reserved, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reserved.UpdatedAt.Equal(pr.UpdatedAt) {
		t.Fatalf("reservation updated_at = %v, want unchanged %v", reserved.UpdatedAt, pr.UpdatedAt)
	}
	if err := st.ReleaseMerge(t.Context(), pr.ID, mergeToken); err != nil {
		t.Fatal(err)
	}
	released, err := st.GetPullRequest(t.Context(), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !released.UpdatedAt.Equal(pr.UpdatedAt) {
		t.Fatalf("release updated_at = %v, want unchanged %v", released.UpdatedAt, pr.UpdatedAt)
	}

	res = pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/status", pr.ID), pullFormValues(token, map[string]string{"status": "closed"}))
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("close after release status = %d, want 303", res.StatusCode)
	}
	res, err = client.Get(srv.URL + fmt.Sprintf("/pulls/%d/merge", pr.ID))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("closed merge form status = %d, want 409", res.StatusCode)
	}
}

type stubPullMergeRepo struct {
	*gitrepo.Repo
	merge func(context.Context, string, string, gitrepo.MergeMethod, string) (*gitrepo.MergeResult, error)
}

func (r *stubPullMergeRepo) Merge(ctx context.Context, base, head string, method gitrepo.MergeMethod, msg string) (*gitrepo.MergeResult, error) {
	return r.merge(ctx, base, head, method, msg)
}

func TestPullMergeTimeoutContextAndConcurrentUpdateReRender(t *testing.T) {
	t.Run("merge receives bounded context and failed merge releases reservation", func(t *testing.T) {
		repo := initPullTestRepo(t)
		mergeErr := errors.New("stop before git mutation")
		var remaining time.Duration
		stub := &stubPullMergeRepo{Repo: repo, merge: func(ctx context.Context, _, _ string, _ gitrepo.MergeMethod, _ string) (*gitrepo.MergeResult, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Error("merge context has no deadline")
			} else {
				remaining = time.Until(deadline)
			}
			return nil, mergeErr
		}}
		srv, st, _, _ := newPullExperimentServerForRepo(t, repo, stub)
		pr := seedOpenPull(t, st, repo)
		client := experimentClient(t)
		token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d", pr.ID))

		res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "merge"}))
		res.Body.Close()
		if res.StatusCode != http.StatusInternalServerError {
			t.Fatalf("stub failure status = %d, want 500", res.StatusCode)
		}
		if remaining <= 100*time.Second || remaining > actions.MergeGitTimeout {
			t.Fatalf("merge context remaining = %v, want close to %v", remaining, actions.MergeGitTimeout)
		}
		releaseToken, err := st.ReserveMerge(t.Context(), pr.ID)
		if err != nil {
			t.Fatalf("failed merge did not release reservation: %v", err)
		}
		if err := st.ReleaseMerge(t.Context(), pr.ID, releaseToken); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("concurrent update re-renders confirmation", func(t *testing.T) {
		repo := initPullTestRepo(t)
		stub := &stubPullMergeRepo{Repo: repo, merge: func(context.Context, string, string, gitrepo.MergeMethod, string) (*gitrepo.MergeResult, error) {
			return nil, gitrepo.ErrConcurrentUpdate
		}}
		srv, st, _, _ := newPullExperimentServerForRepo(t, repo, stub)
		pr := seedOpenPull(t, st, repo)
		client := experimentClient(t)
		token := pullCSRFToken(t, client, srv.URL+fmt.Sprintf("/pulls/%d", pr.ID))

		res := pullPost(t, client, srv.URL+fmt.Sprintf("/pulls/%d/merge", pr.ID), pullFormValues(token, map[string]string{"method": "merge"}))
		body := readBody(t, res)
		if res.StatusCode != http.StatusConflict {
			t.Fatalf("concurrent merge status/body = %d/%.300q", res.StatusCode, body)
		}
		if !strings.Contains(body, "base branch moved") {
			t.Errorf("concurrent re-render missing base-moved error: %.500q", body)
		}
		releaseToken, err := st.ReserveMerge(t.Context(), pr.ID)
		if err != nil {
			t.Fatalf("concurrent merge did not release reservation: %v", err)
		}
		if err := st.ReleaseMerge(t.Context(), pr.ID, releaseToken); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFallbackNavReflectsPullService(t *testing.T) {
	srv, _, _ := newPullExperimentServer(t)
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/missing-fallback-route")
	if err != nil {
		t.Fatalf("GET missing fallback route: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("fallback route status = %d, want 404", res.StatusCode)
	}
	if !strings.Contains(body, `href="/pulls"`) {
		t.Error("repo-backed fallback 404 did not render the pulls nav link")
	}
}

func TestPullRoutesAndNavAbsentWithoutRepo(t *testing.T) {
	srv, _ := newExperimentServer(t)
	client := experimentClient(t)

	for _, path := range []string{"/pulls", "/pulls/new", "/pulls/1", "/pulls/1/files", "/pulls/1/merge"} {
		res, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404 without a repo", path, res.StatusCode)
		}
	}

	res, err := client.Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("issues status = %d, want 200", res.StatusCode)
	}
	if strings.Contains(body, `href="/pulls"`) {
		t.Error("repo-less app should not render the pulls nav link")
	}
}
