// Handler tests for the /api/v1 JSON API. They run against a real SQLite
// store (fresh file DB per test) — the API is a thin JSON layer over the
// store, so the meaningful coverage is the wire contract: auth, status
// codes, envelope shapes, and per-field validation errors. The mount-time
// fail-closed behavior (no token → no /api/v1 at all) is covered by the
// web package's integration tests.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

const testToken = "test-token-1234"

// apiFixture is the test-only production fixture owner behind API adapter
// tests. Method names mirror the small frozen-store convenience surface the
// tests use, but writes/reads go through production actions and seeders.
type apiFixture struct {
	database *db.DB
}

func (f *apiFixture) ctx(ctx context.Context) context.Context {
	return f.database.Context(ctx)
}

func (f *apiFixture) SeedDemoData(ctx context.Context) error {
	return seeders.EnsureDemoData(f.ctx(ctx))
}

func (f *apiFixture) ListDiscussionCategories(ctx context.Context) ([]models.DiscussionCategory, error) {
	return model.Query[models.DiscussionCategory]().OrderBy("name").Get(f.ctx(ctx))
}

func (f *apiFixture) CreateLabel(ctx context.Context, wsID int64, kind string, in store.LabelInput) (int64, error) {
	label, err := actions.CreateLabel(f.ctx(ctx), wsID, kind, actions.LabelInput{Name: in.Name, Color: in.Color})
	if err != nil {
		return 0, err
	}
	return label.ID, nil
}

func (f *apiFixture) CreateIssue(ctx context.Context, wsID int64, in store.IssueInput, authorID int64) (int64, error) {
	issue, err := actions.CreateIssue(f.ctx(ctx), wsID, actions.IssueInput{Title: in.Title, Body: in.Body, LabelIDs: in.LabelIDs}, authorID)
	if err != nil {
		return 0, err
	}
	return issue.ID, nil
}

func (f *apiFixture) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	comment, err := actions.CreateComment(f.ctx(ctx), issueID, body, authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (f *apiFixture) CreateDiscussion(ctx context.Context, wsID int64, in store.DiscussionInput, authorID int64) (int64, error) {
	discussion, err := actions.CreateDiscussion(f.ctx(ctx), wsID, actions.DiscussionInput{Title: in.Title, Body: in.Body, CategoryID: in.CategoryID, LabelIDs: in.LabelIDs}, authorID)
	if err != nil {
		return 0, err
	}
	return discussion.ID, nil
}

func (f *apiFixture) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	thread, err := actions.CreateDiscussionThread(f.ctx(ctx), discussionID, body, authorID)
	if err != nil {
		return 0, err
	}
	return thread.ID, nil
}

func (f *apiFixture) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	reply, err := actions.CreateDiscussionReply(f.ctx(ctx), discussionID, threadID, body, authorID)
	if err != nil {
		return 0, err
	}
	return reply.ID, nil
}

func (f *apiFixture) CreateUser(ctx context.Context, name, passwordHash string) (int64, error) {
	user, err := actions.CreateUser(f.ctx(ctx), name, passwordHash)
	if err != nil {
		return 0, err
	}
	return user.ID, nil
}

func (f *apiFixture) CreateAPIToken(ctx context.Context, userID int64) (string, error) {
	return actions.CreateAPIToken(f.ctx(ctx), userID)
}

func (f *apiFixture) DeleteAPIToken(ctx context.Context, token string) error {
	return actions.DeleteAPIToken(f.ctx(ctx), token)
}

func prepareAPIFixtureDatabase(t *testing.T, database *db.DB) {
	t.Helper()
	if _, err := (db.Migrator{DB: database, Migrations: migrations.All}).Migrate(context.Background()); err != nil {
		t.Fatalf("migrate fixture database: %v", err)
	}
	if err := seeders.EnsureMasterData(database.Context(context.Background())); err != nil {
		t.Fatalf("seed fixture master data: %v", err)
	}
}

// newServer boots the production API handler over a Laravel-migrated temp DB
// and returns the server plus its production fixture handle.
func newServer(t *testing.T) (*httptest.Server, *apiFixture) {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	prepareAPIFixtureDatabase(t, database)
	srv := httptest.NewServer(NewLaravel(testToken, nil, database))
	t.Cleanup(srv.Close)
	return srv, &apiFixture{database: database}
}

// do sends an authorized JSON request and returns status + decoded body.
func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != "" {
		rd = bytes.NewReader([]byte(body))
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if resp.ContentLength != 0 {
		json.NewDecoder(resp.Body).Decode(&out)
	}
	return resp.StatusCode, out
}

func TestAuthRequired(t *testing.T) {
	srv, _ := newServer(t)

	for _, auth := range []string{"", "Bearer wrong", "bearer " + testToken, "Basic " + testToken} {
		req, _ := http.NewRequest("GET", srv.URL+"/api/v1/w/default/issues", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("Authorization %q → status %d, want 401", auth, resp.StatusCode)
		}
	}

	code, _ := do(t, srv, "GET", "/api/v1/w/default/issues", "")
	if code != http.StatusOK {
		t.Fatalf("authorized GET → %d, want 200", code)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/w/default/issues", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("401 Content-Type = %q, want application/json", ct)
	}
}

func TestWrongMethodAndTrailingJSON(t *testing.T) {
	srv, _ := newServer(t)

	req, _ := http.NewRequest("PATCH", srv.URL+"/api/v1/w/default/issues/1/status", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("PATCH status route = %d, want 405", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "POST" {
		t.Fatalf("Allow = %q, want POST", resp.Header.Get("Allow"))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("405 Content-Type = %q", ct)
	}

	// HEAD rides on GET like the std mux's method-scoped patterns.
	req, _ = http.NewRequest("HEAD", srv.URL+"/api/v1/w/default/issues", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD = %d, want 200", resp.StatusCode)
	}

	code, _ := do(t, srv, "POST", "/api/v1/w/default/issues", `{"title":"x"} {"title":"y"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("trailing payload = %d, want 400", code)
	}
	code, _ = do(t, srv, "POST", "/api/v1/w/default/issues", `{"title":"x"}garbage`)
	if code != http.StatusBadRequest {
		t.Fatalf("trailing garbage = %d, want 400", code)
	}
}

func TestNotFoundAndUnknownRoutes(t *testing.T) {
	srv, _ := newServer(t)

	for path, code := range map[string]int{
		"/api/v1/w/default/issues/999":    http.StatusNotFound,
		"/api/v1/w/default/issues/abc":    http.StatusNotFound,
		"/api/v1/nope":                    http.StatusNotFound,
		"/api/v1/w/default/discussions/7": http.StatusNotFound,
	} {
		got, out := do(t, srv, "GET", path, "")
		if got != code {
			t.Fatalf("GET %s = %d, want %d", path, got, code)
		}
		if out["error"].(map[string]any)["message"] == nil {
			t.Fatalf("GET %s error body = %v", path, out)
		}
	}
}

// Per-user api_tokens resolve the Bearer token to a user: writes carry
// that user's author_id, while the shared env token stays anonymous.
func TestPerUserTokenActor(t *testing.T) {
	srv, st := newServer(t)
	ctx := t.Context()

	uid, err := st.CreateUser(ctx, "erin", "irrelevant-hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	userToken, err := st.CreateAPIToken(ctx, uid)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	post := func(token string) map[string]any {
		t.Helper()
		req, err := http.NewRequest("POST", srv.URL+"/api/v1/w/default/issues",
			bytes.NewReader([]byte(`{"title":"actor test"}`)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST with user token → %d, want 201: %v", resp.StatusCode, out)
		}
		return out
	}

	out := post(testToken)
	if issue, _ := out["issue"].(map[string]any); issue["author"] != nil {
		t.Errorf("env-token issue author = %v, want anonymous", issue["author"])
	}

	out = post(userToken)
	issue, _ := out["issue"].(map[string]any)
	author, _ := issue["author"].(map[string]any)
	if author["name"] != "erin" {
		t.Errorf("user-token issue author = %v, want erin", author)
	}

	// Unknown and revoked tokens are 401, and revoking takes effect at
	// request time (no restart needed once the API is mounted).
	for _, token := range []string{"no-such-token", "wrong"} {
		req, _ := http.NewRequest("GET", srv.URL+"/api/v1/w/default/issues", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("Bearer %q → %d, want 401", token, resp.StatusCode)
		}
	}
	if err := st.DeleteAPIToken(ctx, userToken); err != nil {
		t.Fatalf("DeleteAPIToken: %v", err)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/w/default/issues", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token → %d, want 401", resp.StatusCode)
	}
}
