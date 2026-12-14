package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func seedIssue(t *testing.T, dbPath string, title string) int64 {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.CreateIssue(context.Background(), 1,
		store.IssueInput{Title: title, Body: "body of " + title}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestIssueListAndViewLocal(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "first issue")
	o := localOptions(t, db)

	code, out, _ := run(t, o, "issue", "list")
	if code != exitOK {
		t.Fatalf("issue list: exit %d", code)
	}
	if !strings.Contains(out, "first issue") {
		t.Fatalf("issue list missing title:\n%s", out)
	}

	code, out, _ = run(t, o, "issue", "view", itoa(id))
	if code != exitOK || !strings.Contains(out, "title:\tfirst issue") {
		t.Fatalf("issue view: exit %d\n%s", code, out)
	}
}

func TestIssueListSearchStatusQualifierLocal(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "qualified issue")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetIssueStatus(context.Background(), id, store.StatusClosed); err != nil {
		t.Fatal(err)
	}
	st.Close()
	o := localOptions(t, db)

	code, out, _ := run(t, o, "issue", "list", "--search", "is:closed")
	if code != exitOK || !strings.Contains(out, "qualified issue") {
		t.Fatalf("issue list --search is:closed: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "list")
	if code != exitOK || strings.Contains(out, "qualified issue") {
		t.Fatalf("default issue list should still hide closed issues: exit %d\n%s", code, out)
	}
}

// --markdown prints the same document the /markdown endpoints serve —
// the export package shared by all three surfaces.
func TestIssueViewMarkdown(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "first issue")
	o := localOptions(t, db)

	code, out, _ := run(t, o, "comment", "create", itoa(id), "--body", "me too")
	if code != exitOK {
		t.Fatalf("comment create: exit %d\n%s", code, out)
	}

	code, out, _ = run(t, o, "issue", "view", itoa(id), "--markdown")
	if code != exitOK {
		t.Fatalf("view --markdown: exit %d", code)
	}
	for _, want := range []string{"# first issue\n", "- **Status**: open\n", "body of first issue", "## Comments", "me too"} {
		if !strings.Contains(out, want) {
			t.Errorf("--markdown missing %q:\n%s", want, out)
		}
	}

	code, _, _ = run(t, o, "issue", "view", itoa(id), "--markdown", "--json", "title")
	if code != exitUsage {
		t.Fatalf("--markdown --json: exit %d, want %d", code, exitUsage)
	}
	code, _, _ = run(t, o, "issue", "view", itoa(id), "--markdown", "--comments")
	if code != exitUsage {
		t.Fatalf("--markdown --comments: exit %d, want %d", code, exitUsage)
	}
}

func TestIssueCreateJSONAndLifecycle(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)

	code, out, _ := run(t, o, "issue", "create", "--title", "second", "--body", "b2")
	if code != exitOK || !strings.Contains(out, "created issue #1") {
		t.Fatalf("create: exit %d\n%s", code, out)
	}

	code, out, _ = run(t, o, "issue", "list", "--state", "all", "--json", "id,title")
	if code != exitOK {
		t.Fatalf("list --json: exit %d", code)
	}
	if !strings.Contains(out, `"id": 1`) || !strings.Contains(out, `"title": "second"`) {
		t.Fatalf("--json output missing fields:\n%s", out)
	}
	if strings.Contains(out, `"body"`) {
		t.Fatalf("--json leaked unrequested field:\n%s", out)
	}

	for _, tc := range []struct {
		action, want string
	}{
		{"close", "closed issue #1"},
		{"reopen", "reopened issue #1"},
		{"delete", "deleted issue #1"},
	} {
		code, out, _ = run(t, o, "issue", tc.action, "1")
		if code != exitOK || !strings.Contains(out, tc.want) {
			t.Fatalf("issue %s: exit %d want %q got\n%s", tc.action, code, tc.want, out)
		}
	}
}

func TestLocalAsAttributesWrites(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)

	code, out, errOut := run(t, o, "issue", "create", "--title", "attributed", "--body", "body", "--as", "agent-a")
	if code != exitOK {
		t.Fatalf("issue create --as: exit %d\n%s", code, errOut)
	}
	if !strings.Contains(out, "created issue #1") {
		t.Fatalf("issue create output: %q", out)
	}
	code, out, _ = run(t, o, "issue", "view", "1")
	if code != exitOK || !strings.Contains(out, "agent-a") {
		t.Fatalf("issue view missing agent-a author: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "view", "1", "--json", "author")
	if code != exitOK || !strings.Contains(out, `"created_via"`) || !strings.Contains(out, `"local-as"`) {
		t.Fatalf("issue view --json author missing local-as provenance: exit %d\n%s", code, out)
	}
	if !strings.Contains(out, `"avatar_key"`) || !strings.Contains(out, `"name": "agent-a"`) {
		t.Fatalf("issue view --json author should expose avatar_key without decorating name: exit %d\n%s", code, out)
	}

	code, _, errOut = run(t, o, "comment", "create", "1", "--body", "from another agent", "--as", "agent-b")
	if code != exitOK {
		t.Fatalf("comment create --as: exit %d\n%s", code, errOut)
	}
	code, out, _ = run(t, o, "issue", "view", "1", "--comments")
	if code != exitOK || !strings.Contains(out, "agent-b") {
		t.Fatalf("issue comments missing agent-b author: exit %d\n%s", code, out)
	}

	// ZATUDAN_AS supplies the default when the flag is absent.
	o.getenv = func(key string) string {
		if key == "ZATUDAN_AS" {
			return "agent-env"
		}
		return ""
	}
	code, _, errOut = run(t, o, "comment", "create", "1", "--body", "from env")
	if code != exitOK {
		t.Fatalf("comment create ZATUDAN_AS: exit %d\n%s", code, errOut)
	}
	code, out, _ = run(t, o, "issue", "view", "1", "--comments")
	if code != exitOK || !strings.Contains(out, "agent-env") {
		t.Fatalf("issue comments missing env author: exit %d\n%s", code, out)
	}
}

func TestLocalAsRejectsRemoteMode(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)
	code, _, errOut := run(t, o, "issue", "list", "--server", "http://localhost:8080", "--as", "agent-a")
	if code != exitUsage || !strings.Contains(errOut, "--as is local-mode only") {
		t.Fatalf("remote --as: exit %d, want usage error; stderr:\n%s", code, errOut)
	}
}

func TestIssueEditAndComment(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "edit me")
	o := localOptions(t, db)

	code, _, _ := run(t, o, "issue", "edit", itoa(id), "--title", "edited")
	if code != exitOK {
		t.Fatalf("edit: exit %d", code)
	}
	code, out, _ := run(t, o, "issue", "view", itoa(id))
	if code != exitOK || !strings.Contains(out, "title:\tedited") {
		t.Fatalf("view after edit:\n%s", out)
	}

	code, out, _ = run(t, o, "comment", "create", itoa(id), "--body", "looks good")
	if code != exitOK || !strings.Contains(out, "created comment #1") {
		t.Fatalf("comment create: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "view", itoa(id), "--comments")
	if code != exitOK || !strings.Contains(out, "looks good") {
		t.Fatalf("view --comments:\n%s", out)
	}
}

func TestBodyFilestdin(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)
	o.stdin = strings.NewReader("stdin body\n")

	code, _, _ := run(t, o, "issue", "create", "--title", "piped", "--body-file", "-")
	if code != exitOK {
		t.Fatalf("create --body-file -: exit %d", code)
	}
	code, out, _ := run(t, o, "issue", "view", "1")
	if code != exitOK || !strings.Contains(out, "stdin body") {
		t.Fatalf("view piped body:\n%s", out)
	}
}

// The CLI default intentionally stays repository/working-directory local.
// Cross-agent sharing is an explicit opt-in through ZATUDAN_DB or --db (see
// .agents/skills/zatudan-agent-guide), not a change to command defaults.
func TestDefaultDBPathRemainsWorkingDirectoryLocal(t *testing.T) {
	bf := &backendFlags{}
	if got := bf.dbPath(); got != "zatudan.db" {
		t.Fatalf("dbPath() = %q, want zatudan.db", got)
	}
	bf.db = "shared.db"
	if got := bf.dbPath(); got != "shared.db" {
		t.Fatalf("explicit dbPath() = %q, want shared.db", got)
	}
}

func TestUsageErrors(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)
	for _, args := range [][]string{
		{"issue"},                    // missing action
		{"issue", "bogus"},           // unknown action
		{"issue", "view"},            // missing number
		{"issue", "view", "abc"},     // bad number
		{"issue", "create"},          // missing --title
		{"issue", "view", "1", "-w"}, // -w without --server
		{"api", "/issues"},           // remote-only
		{"auth", "token"},            // missing --user
		{"discussion"},               // missing action
		{"discussion", "bogus"},      // unknown action
		{"wat"},                      // unknown command
	} {
		code, _, errOut := run(t, o, args...)
		if code != exitUsage {
			t.Fatalf("args %v: want exit %d, got %d (stderr %q)", args, exitUsage, code, errOut)
		}
	}

	// Leaf flag errors print that leaf's help rather than the top-level
	// command index, so the correction is visible where the mistake happened.
	code, _, errOut := run(t, o, "issue", "edit", "1", "--state", "closed")
	if code != exitUsage || !strings.Contains(errOut, "usage: zatu issue edit N") || strings.Contains(errOut, "Core commands:") {
		t.Fatalf("leaf flag error: exit %d, want leaf usage on stderr:\n%s", code, errOut)
	}
}

// -h/--help works at every level — top, group and leaf — and always
// exits 0 with the help text on stdout (stderr stays clean for errors).
func TestHelp(t *testing.T) {
	db := t.TempDir() + "/test.db"
	o := localOptions(t, db)

	// Top level: bare invocation, "help" and the flag forms.
	for _, args := range [][]string{
		{}, {"help"}, {"--help"}, {"-h"},
	} {
		code, out, errOut := run(t, o, args...)
		if code != exitOK || !strings.Contains(out, "Core commands:") || !strings.Contains(out, "Agent coordination:") {
			t.Fatalf("args %v: exit %d, want usage on stdout:\n%s\nstderr: %s", args, code, out, errOut)
		}
	}

	// The sharing guidance is opt-in: the help names ZATUDAN_DB while the
	// command default itself remains the cwd database (tested above).
	topCode, topOut, _ := run(t, o, "--help")
	if topCode != exitOK || !strings.Contains(topOut, `export ZATUDAN_DB="$HOME/.config/zatudan/zatudan.db"`) {
		t.Fatalf("top-level help missing shared-DB opt-in guidance: exit %d\n%s", topCode, topOut)
	}

	// Group level prints the group's actions.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"issue", "--help"}, "usage: zatu issue <action>"},
		{[]string{"issue", "help"}, "usage: zatu issue <action>"},
		{[]string{"discussion", "-h"}, "usage: zatu discussion <action>"},
		{[]string{"comment", "--help"}, "usage: zatu comment <action>"},
		{[]string{"label", "--help"}, "usage: zatu label <action>"},
		{[]string{"auth", "--help"}, "usage: zatu auth token"},
		{[]string{"workspace", "--help"}, "usage: zatu workspace <action>"},
		{[]string{"discussion", "comment", "--help"}, "usage: zatu discussion comment <action>"},
	} {
		code, out, _ := run(t, o, tc.args...)
		if code != exitOK || !strings.Contains(out, tc.want) {
			t.Fatalf("args %v: exit %d, want %q:\n%s", tc.args, code, tc.want, out)
		}
	}

	// Leaf level prints the usage line plus the flag list (the flag
	// definitions themselves, e.g. -state).
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"issue", "list", "--help"}, []string{"usage: zatu issue list [flags]", "-state", "examples:", "zatu issue list --state open"}},
		{[]string{"issue", "view", "-h"}, []string{"usage: zatu issue view N [flags]", "-comments"}},
		{[]string{"issue", "create", "--help"}, []string{"usage: zatu issue create --title T", "-body-file"}},
		{[]string{"comment", "create", "--help"}, []string{"usage: zatu comment create N --body B", "-body-file", "notes:", "Small explicit updates"}},
		{[]string{"discussion", "answer", "--help"}, []string{"usage: zatu discussion answer N --thread T", "-unmark", "The mark points at a thread"}},
		{[]string{"discussion", "categories", "--help"}, []string{"usage: zatu discussion categories [flags]", "-json"}},
		{[]string{"auth", "token", "--help"}, []string{"usage: zatu auth token --user NAME", "-user"}},
		{[]string{"api", "--help"}, []string{"usage: zatu api <path>", "-method"}},
		{[]string{"completion", "--help"}, []string{"usage: zatu completion bash|zsh|fish"}},
	} {
		code, out, _ := run(t, o, tc.args...)
		if code != exitOK {
			t.Fatalf("args %v: exit %d, want %d", tc.args, code, exitOK)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Fatalf("args %v: help missing %q:\n%s", tc.args, w, out)
			}
		}
	}

	// --help after a positional still resolves (flag re-parse in parseLeaf).
	code, out, _ := run(t, o, "issue", "view", "1", "--help")
	if code != exitOK || !strings.Contains(out, "usage: zatu issue view N") {
		t.Fatalf("view 1 --help: exit %d\n%s", code, out)
	}
}

func TestAuthTokenLocal(t *testing.T) {
	db := t.TempDir() + "/test.db"
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := st.CreateUser(context.Background(), "carol", "hashed")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UserByName(context.Background(), "carol"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	o := localOptions(t, db)
	code, out, errOut := run(t, o, "auth", "token", "--user", "carol")
	if code != exitOK {
		t.Fatalf("auth token: exit %d\n%s", code, errOut)
	}
	token := strings.TrimSpace(out)
	if token == "" || !strings.Contains(errOut, `"carol"`) {
		t.Fatalf("auth token output: stdout %q stderr %q", out, errOut)
	}

	st, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := st.APITokenUser(context.Background(), token)
	if err != nil {
		t.Fatalf("issued token does not resolve: %v", err)
	}
	if u.ID != uid {
		t.Fatalf("token resolves to user %d, want %d", u.ID, uid)
	}

	code, _, _ = run(t, o, "auth", "token", "--user", "nobody")
	if code != exitError {
		t.Fatalf("auth token --user nobody: want exit %d got %d", exitError, code)
	}
}

// TestAuthTokenListRevoke exercises the management side: the list shows
// hash prefixes (never plaintext), revoke deletes by prefix id or by an
// explicit --token, and --server is refused everywhere.
func TestAuthTokenListRevoke(t *testing.T) {
	ctx := context.Background()
	db := t.TempDir() + "/test.db"
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(ctx, "dave", "hashed"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	o := localOptions(t, db)

	var tokens []string
	for i := range 2 {
		code, out, _ := run(t, o, "auth", "token", "--user", "dave")
		if code != exitOK {
			t.Fatalf("auth token #%d: exit %d", i, code)
		}
		tokens = append(tokens, strings.TrimSpace(out))
	}

	code, out, _ := run(t, o, "auth", "token", "list")
	if code != exitOK {
		t.Fatalf("token list: exit %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("token list shows %d rows, want 2:\n%s", len(lines), out)
	}
	// Rows print a hash prefix + owner — never the plaintext secret.
	for _, tok := range tokens {
		if strings.Contains(out, tok) {
			t.Fatalf("token list leaked plaintext token")
		}
	}
	if !strings.Contains(out, "dave") {
		t.Fatalf("token list missing user:\n%s", out)
	}

	code, out, _ = run(t, o, "auth", "token", "list", "--json", "id,user")
	if code != exitOK || !strings.Contains(out, `"id"`) || !strings.Contains(out, `"dave"`) {
		t.Fatalf("token list --json: exit %d\n%s", code, out)
	}

	// Revoke the first listed row by its prefix id — and figure out which
	// plaintext it was, so the --token path revokes the *other* token.
	prefix := strings.Fields(lines[0])[0]
	remaining := tokens[0]
	for _, tok := range tokens {
		if strings.HasPrefix(auth.HashToken(tok), prefix) {
			remaining = tokens[1]
			if tok == tokens[1] {
				remaining = tokens[0]
			}
		}
	}
	code, _, errOut := run(t, o, "auth", "token", "revoke", prefix)
	if code != exitOK {
		t.Fatalf("token revoke %s: exit %d\n%s", prefix, code, errOut)
	}
	code, out, _ = run(t, o, "auth", "token", "list")
	if code != exitOK || len(strings.Split(strings.TrimSpace(out), "\n")) != 1 {
		t.Fatalf("after revoke: %d / %q", code, out)
	}

	code, _, _ = run(t, o, "auth", "token", "revoke", "zzzz-nope")
	if code != exitError {
		t.Fatalf("revoke unknown id: want %d got %d", exitError, code)
	}
	code, _, _ = run(t, o, "auth", "token", "revoke", "--token", remaining)
	if code != exitOK {
		t.Fatalf("revoke --token: exit %d", code)
	}
	code, out, _ = run(t, o, "auth", "token", "list")
	if code != exitOK || strings.TrimSpace(out) != "" {
		t.Fatalf("after --token revoke: %d / %q", code, out)
	}

	for _, args := range [][]string{
		{"auth", "token", "--server", "http://x", "--user", "dave"},
		{"auth", "token", "list", "--server", "http://x"},
		{"auth", "token", "revoke", "abc", "--server", "http://x"},
	} {
		if code, _, _ := run(t, o, args...); code != exitUsage {
			t.Fatalf("%v: want usage exit %d got %d", args, exitUsage, code)
		}
	}
}

// Regression: Devin Review findings — validation, -w ordering, --json shape.
func TestReviewRegressions(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "target")
	o := localOptions(t, db)

	code, _, _ := run(t, o, "issue", "create", "--title", "no server", "-w")
	if code != exitUsage {
		t.Fatalf("create -w: exit %d, want %d", code, exitUsage)
	}
	code, out, _ := run(t, o, "issue", "list", "--state", "all")
	if strings.Contains(out, "no server") {
		t.Fatalf("create -w still wrote an issue:\n%s", out)
	}

	code, _, _ = run(t, o, "issue", "edit", itoa(id), "--title", "   ")
	if code != exitError {
		t.Fatalf("edit --title '   ': exit %d, want %d", code, exitError)
	}
	code, out, _ = run(t, o, "issue", "view", itoa(id))
	if !strings.Contains(out, "title:\ttarget") {
		t.Fatalf("bad edit was saved:\n%s", out)
	}
	code, _, _ = run(t, o, "comment", "create", itoa(id),
		"--body", strings.Repeat("x", 10001))
	if code != exitError {
		t.Fatalf("oversized comment: exit %d, want %d", code, exitError)
	}

	code, out, _ = run(t, o, "issue", "view", itoa(id), "--comments",
		"--json", "title,comments")
	if code != exitOK {
		t.Fatalf("view --comments --json: exit %d", code)
	}
	if !strings.Contains(out, `"title": "target"`) || !strings.Contains(out, `"comments"`) {
		t.Fatalf("--json output:\n%s", out)
	}
}

// --template renders views through a Go template (decision: gh's --jq is
// not re-implemented; Go templates are the stdlib answer), and a non-TTY
// stdout never emits ANSI escapes.
func TestTemplateAndNoColor(t *testing.T) {
	db := t.TempDir() + "/test.db"
	seedIssue(t, db, "tmpl issue")
	o := localOptions(t, db)

	code, out, _ := run(t, o, "issue", "list", "--state", "all",
		"--template", "{{range .}}{{.title}}\n{{end}}")
	if code != exitOK || !strings.Contains(out, "tmpl issue") {
		t.Fatalf("issue list --template: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "list", "--state", "all")
	if code != exitOK {
		t.Fatalf("issue list: exit %d", code)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("non-TTY output must not contain ANSI escapes:\n%q", out)
	}

	if code, _, _ := run(t, o, "issue", "list", "--json", "id", "--template", "x"); code != exitUsage {
		t.Fatalf("--json + --template: want %d got %d", exitUsage, code)
	}
	if code, _, _ := run(t, o, "issue", "list", "--template", "{{."); code != exitUsage {
		t.Fatalf("bad template: want %d got %d", exitUsage, code)
	}
}

// Comment moderation verbs on issue comments: edit/delete/hide/unhide
// with reason validation and the unhide --reason guard.
func TestCommentModerationLocal(t *testing.T) {
	db := t.TempDir() + "/test.db"
	id := seedIssue(t, db, "moderate me")
	o := localOptions(t, db)

	code, out, _ := run(t, o, "comment", "create", itoa(id), "--body", "first")
	if code != exitOK || !strings.Contains(out, "created comment #1") {
		t.Fatalf("create: exit %d\n%s", code, out)
	}

	code, out, _ = run(t, o, "comment", "edit", itoa(id), "1", "--body", "revised")
	if code != exitOK || !strings.Contains(out, "updated comment #1") {
		t.Fatalf("edit: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "view", itoa(id), "--comments")
	if code != exitOK || !strings.Contains(out, "revised") || !strings.Contains(out, "[edited]") {
		t.Fatalf("view after edit:\n%s", out)
	}

	// Reason validation: missing and unknown reasons are usage errors.
	for _, args := range [][]string{
		{"comment", "hide", itoa(id), "1"},
		{"comment", "hide", itoa(id), "1", "--reason", "bogus"},
		{"comment", "unhide", itoa(id), "1", "--reason", "spam"},
	} {
		if code, _, _ := run(t, o, args...); code != exitUsage {
			t.Fatalf("args %v: want exit %d, got %d", args, exitUsage, code)
		}
	}

	code, out, _ = run(t, o, "comment", "hide", itoa(id), "1", "--reason", "spam")
	if code != exitOK || !strings.Contains(out, "hidden comment #1") {
		t.Fatalf("hide: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "view", itoa(id), "--comments")
	if code != exitOK || !strings.Contains(out, "[hidden: spam]") {
		t.Fatalf("view after hide:\n%s", out)
	}

	code, out, _ = run(t, o, "comment", "unhide", itoa(id), "1")
	if code != exitOK || !strings.Contains(out, "unhidden comment #1") {
		t.Fatalf("unhide: exit %d\n%s", code, out)
	}

	code, out, _ = run(t, o, "comment", "delete", itoa(id), "1")
	if code != exitOK || !strings.Contains(out, "deleted comment #1") {
		t.Fatalf("delete: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, o, "issue", "view", itoa(id), "--comments")
	if strings.Contains(out, "revised") {
		t.Fatalf("deleted comment still shows:\n%s", out)
	}
}
