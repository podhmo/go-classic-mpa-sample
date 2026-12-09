package feature_test

import (
	"database/sql"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func TestLaravelValidationSessionUsesDatabaseTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	srv, _ := newExperimentServerAt(t, dbPath)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/register")
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res = postLaravelRegister(t, client, srv.URL+"/register", token, url.Values{
		"name":     {"db-session-user"},
		"password": {"short"},
	})
	_ = followRegisterError(t, client, res)

	db, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM laravel_sessions").Scan(&count); err != nil {
		t.Fatalf("count laravel_sessions: %v", err)
	}
	if count == 0 {
		t.Fatal("validation redirect-back did not persist a database session")
	}
}

func TestLaravelRegisterFlowIssuesLaravelSession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/register?next=" + url.QueryEscape("/w/default/issues/3"))
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET register status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/register?next=%2Fw%2Fdefault%2Fissues%2F3"`,
		`name="next" value="/w/default/issues/3"`,
		`autocomplete="new-password"`,
		`autocomplete="username"`,
		`minlength="8"`,
		`maxlength="72"`,
		`href="/login?next=%2Fw%2Fdefault%2Fissues%2F3"`,
	} {
		if !strings.Contains(form, want) {
			t.Errorf("register form missing %q", want)
		}
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/register", url.Values{
		"_token":   {token},
		"name":     {"  alice  "},
		"password": {strings.Repeat("ぱ", 24)},
		"next":     {"/w/default/issues/3"},
	})
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST register status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues/3" {
		t.Errorf("register redirect = %q, want /w/default/issues/3", got)
	}
	user, err := st.UserByName(t.Context(), "alice")
	if err != nil {
		t.Fatalf("UserByName alice: %v", err)
	}
	if user.Name != "alice" {
		t.Errorf("created user name = %q, want trimmed alice", user.Name)
	}
	cookie := laravelSessionCookie(t, res)
	if cookie.Value == "" || !cookie.HttpOnly || cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 0 {
		t.Errorf("session cookie attributes mismatch: %#v", cookie)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with register session: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("registered user is not logged in immediately")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/register?next="+url.QueryEscape("/workspaces"), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET register while logged in: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/workspaces" {
		t.Errorf("logged-in GET register = %d %q, want 303 /workspaces", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestLaravelRegisterRejectsUnsafeNext(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/register")
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/register", url.Values{
		"_token":   {token},
		"name":     {"mallory"},
		"password": {"ぱ1234567"},
		"next":     {"https://evil.example/"},
	})
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST register status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/issues" {
		t.Errorf("unsafe next redirect = %q, want /issues", got)
	}
}

func TestLaravelRegisterValidationContract(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/register?next=" + url.QueryEscape("/w/default/issues"))
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	for _, tt := range []struct {
		name     string
		form     url.Values
		want     string
		oldName  string
		password string
	}{
		{
			name: "trimmed whitespace name is required",
			form: url.Values{"name": {"   "}, "password": {"password123"}, "next": {"https://evil.example/"}},
			want: "Name is required.",
		},
		{
			name:     "short password",
			form:     url.Values{"name": {"  bob  "}, "password": {strings.Repeat("あ", 7)}, "next": {"https://evil.example/"}},
			want:     "Password must be 8 characters or more.",
			oldName:  "bob",
			password: strings.Repeat("あ", 7),
		},
		{
			name:     "long password",
			form:     url.Values{"name": {"bob"}, "password": {strings.Repeat("ぱ", 25)}, "next": {"/w/default/issues"}},
			want:     "Password must be 72 bytes or fewer.",
			password: strings.Repeat("ぱ", 25),
		},
		{
			name:    "long unicode name",
			form:    url.Values{"name": {strings.Repeat("名", 101)}, "password": {"password123"}, "next": {"/w/default/issues"}},
			want:    "Name must be 100 characters or fewer.",
			oldName: strings.Repeat("名", 101),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := postLaravelRegister(t, client, srv.URL+"/register", token, tt.form)
			body := followRegisterError(t, client, res)
			if !strings.Contains(body, tt.want) {
				t.Errorf("register error missing %q", tt.want)
			}
			if tt.oldName != "" && !strings.Contains(body, `value="`+tt.oldName+`"`) {
				t.Errorf("redirect-back does not preserve normalized old name %q", tt.oldName)
			}
			if tt.password != "" && strings.Contains(body, `value="`+tt.password+`"`) {
				t.Errorf("password was flashed back into the form")
			}
			if !strings.Contains(body, `name="next" value="/issues"`) && !strings.Contains(body, `name="next" value="/w/default/issues"`) {
				t.Errorf("redirect-back does not carry a sanitized next input")
			}
		})
	}

	res = postLaravelRegister(t, client, srv.URL+"/register", token, url.Values{
		"name":     {"ALICE"},
		"password": {"password123"},
		"next":     {"/w/default/issues"},
	})
	body := followRegisterError(t, client, res)
	if !strings.Contains(body, "That name is already taken.") {
		t.Errorf("duplicate register error missing: %.200q", body)
	}
}

func TestLaravelLoginIssuesLaravelSession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/login?next=" + url.QueryEscape("/w/default/issues"))
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET login status = %d, want 200", res.StatusCode)
	}
	if !strings.Contains(form, `autocomplete="current-password"`) || !strings.Contains(form, `autocomplete="username"`) {
		t.Errorf("login form does not preserve password-manager autocomplete contract")
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/login", url.Values{
		"_token":   {token},
		"name":     {"alice"},
		"password": {"password"},
		"next":     {"/w/default/issues"},
	})
	if err != nil {
		t.Fatalf("POST login: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST login status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues" {
		t.Errorf("login redirect = %q, want /w/default/issues", got)
	}
	var sessionCookie *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			sessionCookie = cookie
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %#v, want Laravel session cookie", sessionCookie)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(sessionCookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with session: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("Laravel layout does not resolve the newly issued Laravel session")
	}
}

func TestLaravelLoginRememberMeReauthenticatesAfterSessionEnds(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/login")
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/login", url.Values{
		"_token":   {token},
		"name":     {"alice"},
		"password": {"password"},
		"next":     {"/workspaces"},
		"remember": {"1"},
	})
	if err != nil {
		t.Fatalf("POST login: %v", err)
	}
	_ = readBody(t, res)
	var rememberCookie *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == "remember_web" {
			rememberCookie = cookie
		}
	}
	if rememberCookie == nil || rememberCookie.Value == "" || !rememberCookie.HttpOnly || rememberCookie.MaxAge <= 0 {
		t.Fatalf("remember cookie = %#v, want persistent HttpOnly remember_web", rememberCookie)
	}

	withoutSession := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(rememberCookie)
	res, err = withoutSession.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with remember cookie: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("remember cookie did not reauthenticate the user")
	}
}

func TestLaravelLoginValidationAndFailureUseRedirectBack(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/login")
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/login", url.Values{
		"_token":   {token},
		"name":     {"alice"},
		"password": {"wrong"},
		"next":     {"https://evil.example/"},
		"remember": {"1"},
	})
	if err != nil {
		t.Fatalf("POST bad login: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("bad login status = %d, want redirect-back 302", res.StatusCode)
	}

	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET redirect-back login: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Name or password is incorrect.") {
		t.Errorf("redirect-back login does not include credential error")
	}
	if !strings.Contains(body, `value="alice"`) {
		t.Errorf("redirect-back login does not preserve old name input")
	}
	if !strings.Contains(body, `value="1" checked`) {
		t.Errorf("redirect-back login does not preserve remember-me checkbox input")
	}
	if strings.Contains(body, `value="wrong"`) {
		t.Errorf("password input was flashed back into the form")
	}
	if !strings.Contains(body, `name="next" value="/issues"`) {
		t.Errorf("unsafe next value was not sanitized to /issues")
	}
}

func TestLaravelLogoutEndsLaravelSession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	loginLaravel(t, client, srv.URL, "alice", "password")

	res, err := client.PostForm(srv.URL+"/logout", nil)
	if err != nil {
		t.Fatalf("POST logout: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout status = %d, want 303", res.StatusCode)
	}

	res, err = client.Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET workspaces after logout: %v", err)
	}
	body := readBody(t, res)
	if strings.Contains(body, "@alice") {
		t.Error("Laravel session user remains visible after logout")
	}
}

func TestLaravelLogoutKeepsTokenlessSameOriginContract(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	postLogout := func(headers map[string]string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/logout", nil)
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST logout: %v", err)
		}
		_ = readBody(t, res)
		return res
	}
	visibleUser := func() bool {
		t.Helper()
		res, err := client.Get(srv.URL + "/workspaces")
		if err != nil {
			t.Fatalf("GET workspaces: %v", err)
		}
		return strings.Contains(readBody(t, res), "@alice")
	}

	loginLaravel(t, client, srv.URL, "alice", "password")
	res := postLogout(nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("tokenless same-origin logout status = %d, want 303", res.StatusCode)
	}
	if visibleUser() {
		t.Fatal("tokenless same-origin logout did not end the Laravel session")
	}

	loginLaravel(t, client, srv.URL, "alice", "password")
	res = postLogout(map[string]string{"Sec-Fetch-Site": "cross-site"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site logout status = %d, want 403", res.StatusCode)
	}
	if !visibleUser() {
		t.Fatal("cross-site logout ended the Laravel session")
	}
}

func loginLaravel(t *testing.T, client *http.Client, baseURL, name, password string) {
	t.Helper()
	res, err := client.Get(baseURL + "/login")
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(baseURL+"/login", url.Values{
		"_token":   {token},
		"name":     {name},
		"password": {password},
		"next":     {"/workspaces"},
	})
	if err != nil {
		t.Fatalf("POST login: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST login status = %d, want 303", res.StatusCode)
	}
}

func TestLegacySessionCookieDoesNotAuthenticate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	srv, st, database := newExperimentServerWithDatabase(t, dbPath)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	userID, err := st.CreateUser(t.Context(), "alice", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	// Production drops the legacy sessions table. Explicitly enter the
	// classic compatibility path to create one valid legacy cookie, then
	// prove the Laravel production server still ignores it.
	classicStore, err := store.FromDB(database.DB.Pool())
	if err != nil {
		t.Fatalf("store.FromDB: %v", err)
	}
	legacyToken, err := classicStore.CreateSession(t.Context(), userID, legacyweb.SessionTTL)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: legacyToken})
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with legacy session cookie: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET workspaces status = %d, want 200", res.StatusCode)
	}
	if strings.Contains(body, "@alice") || strings.Contains(body, `action="/logout"`) {
		t.Fatal("legacy session cookie authenticated the browser request")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/missing-fallback-route", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: legacyToken})
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET fallback route with legacy session cookie: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("fallback route status = %d, want 404", res.StatusCode)
	}
}

func TestLaravelSessionSurvivesServerRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	first, st := newExperimentServerAt(t, dbPath)
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	loginLaravel(t, client, first.URL, "alice", "password")
	res, err := client.Get(first.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET workspaces before restart: %v", err)
	}
	_ = readBody(t, res)
	var sessionCookie *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" && cookie.Value != "" {
			copy := *cookie
			sessionCookie = &copy
		}
	}
	if sessionCookie == nil {
		t.Fatal("no Laravel session cookie before restart")
	}
	first.Close()

	second, _ := newExperimentServerAt(t, dbPath)
	defer second.Close()
	req, err := http.NewRequest(http.MethodGet, second.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(sessionCookie)
	res, err = experimentClient(t).Do(req)
	if err != nil {
		t.Fatalf("GET workspaces after restart: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Error("Laravel session did not survive server restart")
	}
}

func TestLaravelErrorPageResolvesCurrentUser(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	loginLaravel(t, client, srv.URL, "alice", "password")

	res, err := client.Get(srv.URL + "/w/missing/issues")
	if err != nil {
		t.Fatalf("GET missing workspace: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET missing workspace status = %d, want 404: %s", res.StatusCode, body)
	}
	if !strings.Contains(body, "@alice") {
		t.Error("Laravel-rendered error page did not resolve the authenticated user")
	}
}

func TestLegacyFallbackNotFoundUsesLaravelCurrentUser(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashBcryptPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	loginLaravel(t, client, srv.URL, "alice", "password")

	res, err := client.Get(srv.URL + "/missing-fallback-route")
	if err != nil {
		t.Fatalf("GET missing fallback route: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("fallback route status = %d, want 404", res.StatusCode)
	}
	if !strings.Contains(body, "@alice") {
		t.Error("styled fallback 404 did not resolve the Laravel-authenticated user")
	}
}

func TestLaravelLoginMigratesLegacyArgonPasswordThroughModelAction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	srv, _, database := newExperimentServerWithDatabase(t, dbPath)
	defer srv.Close()
	client := experimentClient(t)

	legacy, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := database.DB.Pool().ExecContext(t.Context(),
		"INSERT INTO users(name, password_hash, created_at) VALUES('legacy', ?, '2026-01-01 00:00:00')", legacy); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}

	loginLaravel(t, client, srv.URL, "legacy", "correct horse")
	res, err := client.Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET workspaces: %v", err)
	}
	if body := readBody(t, res); !strings.Contains(body, "@legacy") {
		t.Error("legacy user did not log in through the Laravel auth flow")
	}

	var migrated, old sql.NullString
	if err := database.DB.Pool().QueryRowContext(t.Context(),
		"SELECT password, password_hash FROM users WHERE name = 'legacy'").Scan(&migrated, &old); err != nil {
		t.Fatalf("read migrated user: %v", err)
	}
	if !migrated.Valid || !strings.HasPrefix(migrated.String, "$2y$") {
		t.Errorf("migrated bcrypt password = %#v, want $2y$ hash", migrated)
	}
	if old.Valid {
		t.Errorf("legacy password hash remains after login migration: %q", old.String)
	}
}

func TestLaravelLoginSkipsMigrationForLegacyPasswordBeyondBcryptLimit(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	srv, _, database := newExperimentServerWithDatabase(t, dbPath)
	defer srv.Close()
	client := experimentClient(t)
	password := strings.Repeat("x", 73)

	legacy, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := database.DB.Pool().ExecContext(t.Context(),
		"INSERT INTO users(name, password_hash, created_at) VALUES('long-legacy', ?, '2026-01-01 00:00:00')", legacy); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}

	loginLaravel(t, client, srv.URL, "long-legacy", password)
	var migrated, old sql.NullString
	if err := database.DB.Pool().QueryRowContext(t.Context(),
		"SELECT password, password_hash FROM users WHERE name = 'long-legacy'").Scan(&migrated, &old); err != nil {
		t.Fatalf("read legacy user: %v", err)
	}
	if migrated.Valid {
		t.Errorf("overlong legacy password was migrated to bcrypt: %q", migrated.String)
	}
	if !old.Valid {
		t.Error("overlong legacy password hash was cleared")
	}
}
