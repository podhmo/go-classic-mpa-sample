package feature_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	laravel "go.laravel.com"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
)

func newExperimentServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	return newExperimentServerAt(t, filepath.Join(t.TempDir(), "test.db"))
}

func newExperimentServerAt(t *testing.T, dbPath string) (*httptest.Server, *store.Store) {
	t.Helper()
	srv, st, _ := newExperimentServerWithDatabase(t, dbPath)
	return srv, st
}

func newExperimentServerWithDatabase(t *testing.T, dbPath string) (*httptest.Server, *store.Store, *bootstrap.Database) {
	t.Helper()
	database, err := bootstrap.OpenDatabase("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("bootstrap.OpenDatabase: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("database.Close: %v", err)
		}
	})
	st, err := store.FromMigratedDB(database.DB.Pool())
	if err != nil {
		t.Fatalf("store.FromMigratedDB: %v", err)
	}
	if err := seeders.EnsureMasterData(database.DB.Context(t.Context())); err != nil {
		t.Fatalf("EnsureMasterData: %v", err)
	}

	legacy := legacyweb.NewFallback(nil, legacyweb.WithUserResolver(compatibility.CurrentUser))
	infrastructure := bootstrap.MountStatic(bootstrap.MountAPI(legacy, api.NewLaravel("test-token", nil, database.DB), true))
	app, err := bootstrap.NewWithDatabase(infrastructure, nil, database)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})

	return httptest.NewServer(bootstrap.FrontController(app, infrastructure)), st, database
}

func applicationHub(t *testing.T, app *laravel.App) *events.Hub {
	t.Helper()
	return services.From(app.Context(t.Context())).Hub
}

func experimentClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func csrfToken(t *testing.T, body string) string {
	t.Helper()
	token := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(body)
	if len(token) != 2 {
		t.Fatalf("no CSRF token in form")
	}
	return token[1]
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	return string(body)
}

func assertCSRFMismatch(t *testing.T, res *http.Response) {
	t.Helper()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("CSRF mismatch status = %d, want 403", res.StatusCode)
	}
	if got := res.Header.Get("X-CSRF-Error"); got != "token-mismatch" {
		t.Fatalf("X-CSRF-Error = %q, want token-mismatch", got)
	}
}

func laravelSessionCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			return cookie
		}
	}
	t.Fatalf("response has no Laravel session cookie")
	return nil
}

func postLaravelRegister(t *testing.T, client *http.Client, rawURL, token string, form url.Values) *http.Response {
	t.Helper()
	form.Set("_token", token)
	res, err := client.PostForm(rawURL, form)
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	return res
}

func followRegisterError(t *testing.T, client *http.Client, res *http.Response) string {
	t.Helper()
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid register status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err := client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET register redirect-back: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("redirect-back status = %d, want 200", res.StatusCode)
	}
	return body
}

func postPartialForm(t *testing.T, client *http.Client, rawURL string, form url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Partial", "1")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST partial %s: %v", rawURL, err)
	}
	return res
}

func getRedirectBack(t *testing.T, srvURL string, res *http.Response) string {
	t.Helper()
	location := res.Header.Get("Location")
	if location == "" {
		t.Fatal("redirect-back response has no Location")
	}
	if strings.HasPrefix(location, "/") {
		location = srvURL + location
	}
	return location
}
