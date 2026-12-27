package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/tests"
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
	client := tests.New(t)

	client.Get("/w/default/issues/999").AssertNotFound().
		AssertSee(`class="error-page card"`).
		AssertSee(`<p class="error-code">404</p>`).
		AssertSee("Not found").
		AssertSee("The page or issue you are looking for does not exist or may have been deleted.").
		AssertSee("Back to issues").
		AssertSee(`class="site-header"`)

	client.WithCookie("lang", "ja").Get("/w/default/issues/999").AssertNotFound().
		AssertSee("見つかりません").
		AssertSee("お探しのページまたはイシューは存在しないか、削除された可能性があります。")
}

func TestMigratedServerErrorUsesStyledGenericPage(t *testing.T) {
	database, err := bootstrap.OpenDatabase("sqlite::memory:")
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}

	legacy := legacyweb.New(classicStore(t, database), legacyweb.WithAPIToken("test-token"))
	app, err := bootstrap.NewComparisonWithDatabase(legacy, nil, database)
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

	res = pullPostWithHeaders(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "refs/heads/main",
		"head":  "refs/heads/main",
		"title": "same refs",
	}), map[string]string{"X-Partial": "1"})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("same-ref status = %d, want 422", res.StatusCode)
	}
	if !strings.Contains(body, `id="f-refs-error"`) || !strings.Contains(body, "Base and head must be different refs.") {
		t.Errorf("same-ref partial body missing inline copy:\n%s", body)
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
	res = pullPostWithHeaders(t, client, srv.URL+"/pulls", pullFormValues(token, map[string]string{
		"base":  "refs/heads/main",
		"head":  "refs/heads/feat",
		"title": "duplicate pair",
	}), map[string]string{"X-Partial": "1"})
	body = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate pair status = %d, want 409", res.StatusCode)
	}
	if !strings.Contains(body, `id="f-refs-error"`) || !strings.Contains(body, "An open pull request for the same base and head already exists.") {
		t.Errorf("duplicate partial body missing inline copy:\n%s", body)
	}
}

func TestCSRFFailureKeepsTokenMismatchHeaderOnStyledError(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/workspaces", url.Values{
		"slug": {"csrf"},
		"name": {"csrf"},
	}).AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch").
		AssertSee(`class="error-page card"`)
}
