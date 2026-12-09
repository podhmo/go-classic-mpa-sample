package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func classicStore(t *testing.T, database *bootstrap.Database) *store.Store {
	t.Helper()
	st, err := store.FromMigratedDB(database.DB.Pool())
	if err != nil {
		t.Fatalf("store.FromMigratedDB: %v", err)
	}
	return st
}

func TestMigratedNotFoundUsesStyledLocalizedErrorPage(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/issues/999")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing issue status = %d, want 404", res.StatusCode)
	}
	for _, want := range []string{
		`class="error-page card"`,
		`<p class="error-code">404</p>`,
		"Not found",
		"The page or issue you are looking for does not exist or may have been deleted.",
		"Back to issues",
		`class="site-header"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("404 body missing %q", want)
		}
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/w/default/issues/999", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "lang=ja")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "見つかりません") || !strings.Contains(body, "お探しのページまたはイシューは存在しないか、削除された可能性があります。") {
		t.Fatalf("Japanese 404 body did not use legacy localized copy:\n%s", body)
	}
}

func TestMigratedServerErrorUsesStyledGenericPage(t *testing.T) {
	database, err := bootstrap.OpenDatabase("sqlite::memory:")
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}

	legacy := legacyweb.New(classicStore(t, database), legacyweb.WithAPIToken("test-token"))
	app, err := bootstrap.NewWithDatabase(legacy, nil, events.NewHub(), database)
	if err != nil {
		t.Fatalf("NewWithDatabase: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})
	if err := database.Close(); err != nil {
		t.Fatalf("database.Close: %v", err)
	}
	srv := httptest.NewServer(bootstrap.FrontController(app, legacy))
	defer srv.Close()

	res, err := experimentClient(t).Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("failing workspaces status = %d, want 500", res.StatusCode)
	}
	for _, want := range []string{
		`class="error-page card"`,
		`<p class="error-code">500</p>`,
		"Internal server error",
		"Something went wrong on our side. Please try again.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("500 body missing %q", want)
		}
	}
	if strings.Contains(body, "database is closed") {
		t.Error("500 page exposed the underlying error")
	}
}

func TestPullErrorPagesKeepLegacyDomainCopy(t *testing.T) {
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
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("same-ref status = %d, want 422", res.StatusCode)
	}
	if !strings.Contains(body, "Same ref") || !strings.Contains(body, "Base and head must be different refs.") {
		t.Errorf("same-ref error body missing legacy copy:\n%s", body)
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
	body = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate pair status = %d, want 409", res.StatusCode)
	}
	if !strings.Contains(body, "Duplicate pull request") || !strings.Contains(body, "An open pull request for the same base and head already exists.") {
		t.Errorf("duplicate error body missing legacy copy:\n%s", body)
	}
}

func TestCSRFFailureKeepsTokenMismatchHeaderOnStyledError(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()

	res, err := experimentClient(t).PostForm(srv.URL+"/workspaces", url.Values{
		"slug": {"csrf"},
		"name": {"csrf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	assertCSRFMismatch(t, res)
	if !strings.Contains(body, `class="error-page card"`) {
		t.Error("CSRF failure did not use the styled error page")
	}
}
