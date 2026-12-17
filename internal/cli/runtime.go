//declscope:shared

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// usageError marks misuse (bad flags, missing args) — exit 2 with usage.
// usage is a pre-rendered leaf help text when the error belongs to one
// leaf command; empty means fall back to top-level usage.
type usageError struct {
	msg   string
	usage string
}

func (e usageError) Error() string { return e.msg }

// errHelp means -h/--help was passed and the relevant help text was
// already printed; Run maps it to a clean exit rather than an error.
var errHelp = errors.New("cli: help requested")

// isHelpArg reports whether s asks for help at any command level.
func isHelpArg(s string) bool {
	return s == "help" || s == "--help" || s == "-h"
}

// backendFlags are the flags every resource command accepts. They are
// defined per-leaf-command flagset because flag.Parse stops at the first
// positional argument — `zatu issue list --db x` must parse --db itself.
type backendFlags struct {
	//declscope:shared(test)
	db     string
	server string
	token  string
	//declscope:private
	as string
	//declscope:private
	ws string
}

func (o Options) addBackendFlags(fs *flag.FlagSet) *backendFlags {
	b := &backendFlags{}
	fs.StringVar(&b.db, "db", o.getenv("ZATUDAN_DB"), "SQLite database file for local mode (env ZATUDAN_DB, default zatudan.db)")
	fs.StringVar(&b.server, "server", o.getenv("ZATUDAN_SERVER"), "server base URL for remote mode (env ZATUDAN_SERVER)")
	fs.StringVar(&b.token, "token", o.getenv("ZATUDAN_TOKEN"), "Bearer token for remote mode (env ZATUDAN_TOKEN)")
	fs.StringVar(&b.as, "as", o.getenv("ZATUDAN_AS"), "display name for local-mode writes (env ZATUDAN_AS); creates a local-as user if needed")
	fs.StringVar(&b.ws, "workspace", o.getenv("ZATUDAN_WORKSPACE"), `workspace slug for issue/discussion commands (env ZATUDAN_WORKSPACE, default "default")`)
	return b
}

// dbPath resolves the local database path, defaulting to zatudan.db like
// the server's -db flag. Agents that need cross-directory coordination opt
// into a shared path explicitly through --db or ZATUDAN_DB.
// wsSlug resolves the workspace scope, defaulting to "default" — the one
// every fresh database starts with.
func (b *backendFlags) wsSlug() string {
	if b.ws == "" {
		return store.DefaultWorkspaceSlug
	}
	return b.ws
}

func (b *backendFlags) dbPath() string {
	if b.db == "" {
		return "zatudan.db"
	}
	return b.db
}

// authorName normalizes the local display name. Empty means anonymous;
// the length rule matches the web registration form's account-name limit.
func (b *backendFlags) authorName() (string, error) {
	name := strings.TrimSpace(b.as)
	if name == "" {
		return "", nil
	}
	if utf8.RuneCountInString(name) > store.MaxUserNameRunes {
		return "", usageError{msg: fmt.Sprintf("--as must be %d characters or fewer", store.MaxUserNameRunes)}
	}
	return name, nil
}

// backend opens the backend for the given flags: --server/ZATUDAN_SERVER
// selects remote mode, anything else opens the local database. The
// returned io.Closer is nil for remote backends.
func (o Options) backend(ctx context.Context, b *backendFlags) (backendSet, io.Closer, error) {
	return o.backendIn(ctx, b, b.wsSlug())
}

// backendIn opens the backend scoped to an explicit workspace slug; ws==""
// means unscoped (workspace management verbs must work even when no
// workspace exists — e.g. after deleting default).
func (o Options) backendIn(ctx context.Context, b *backendFlags, ws string) (backendSet, io.Closer, error) {
	as, err := b.authorName()
	if err != nil {
		return backendSet{}, nil, err
	}
	if b.server != "" {
		if as != "" {
			return backendSet{}, nil, usageError{msg: "--as is local-mode only; remote writes use the --token user's name"}
		}
		warnPlaintext(o.stderr, b.server, b.token)
		be, err := o.openRemote(b.server, b.token, ws)
		return be, nil, err
	}
	return o.openLocal(ctx, b.dbPath(), ws, as)
}

// warnPlaintext warns when an API token is about to travel over
// unencrypted HTTP to a non-loopback host — anyone on the path could
// replay it. A warning rather than an error: http to loopback is the
// normal case, and a hard refusal would also block exotic-but-valid
// setups (a trusted LAN box, an SSH tunnel).
func warnPlaintext(w io.Writer, server, token string) {
	if token == "" {
		return
	}
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "http" {
		return
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return
	}
	fmt.Fprintf(w, "warning: %s is plaintext http; the API token will be sent unencrypted\n", server)
}

// nameFlag is a repeatable string flag (--label a --label b).
type nameFlag []string

func (n *nameFlag) String() string { return strings.Join(*n, ",") }
func (n *nameFlag) Set(v string) error {
	*n = append(*n, v)
	return nil
}

// issueNumber parses a positional issue/comment id argument.
func issueNumber(args []string, i int) (int64, error) {
	return argNumber(args, i, "issue")
}

// argNumber parses a positional id argument; noun names the resource in
// error messages ("issue", "discussion").
func argNumber(args []string, i int, noun string) (int64, error) {
	if len(args) <= i {
		return 0, usageError{msg: "missing " + noun + " number"}
	}
	n, err := strconv.ParseInt(args[i], 10, 64)
	if err != nil || n < 1 {
		return 0, usageError{msg: fmt.Sprintf("invalid %s number %q", noun, args[i])}
	}
	return n, nil
}

// parseLeaf parses a leaf command's args, rejecting leftover positionals.
// argHint is the leaf's argument synopsis for the --help usage line
// ("N --body B"); every leaf implicitly accepts the backend flags, so
// "[flags]" is appended unconditionally. flag.Parse stops at the first
// positional, so it is re-run on the remainder — gh-style
// `issue view 1 --json title` parses the same as `issue view --json title 1`.
// -h/--help prints the leaf's usage and flag list, then bubbles up as
// errHelp.
func (o Options) parseLeaf(fs *flag.FlagSet, argHint string, args []string, allow int) ([]string, error) {
	fs.SetOutput(io.Discard)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				o.printLeafUsage(fs, argHint)
				return nil, errHelp
			}
			return nil, leafUsageError(fs, argHint, err.Error())
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		if len(positional) > allow {
			return nil, leafUsageError(fs, argHint, fmt.Sprintf("unexpected arguments: %s", strings.Join(positional[allow:], " ")))
		}
		args = rest[1:]
	}
	return positional, nil
}

// readBody resolves --body / --body-file ("-" means stdin), exactly like
// gh's --body-file convention.
func (o Options) readBody(body, bodyFile string) (string, error) {
	if bodyFile == "" {
		return body, nil
	}
	var data []byte
	var err error
	if bodyFile == "-" {
		data, err = io.ReadAll(o.stdin)
	} else {
		data, err = os.ReadFile(bodyFile)
	}
	if err != nil {
		return "", fmt.Errorf("read body file: %w", err)
	}
	return string(data), nil
}

// resolveLabelIDs maps label names to ids through the backend's label list
// (the CLI takes names like gh's --label, the store takes ids).
func resolveLabelIDs(ctx context.Context, b labelCatalogBackend, kind string, names []string) ([]int64, error) {
	if len(names) == 0 {
		return nil, nil
	}
	all, err := b.ListLabels(ctx, kind)
	if err != nil {
		return nil, err
	}
	byName := map[string]int64{}
	for _, l := range all {
		byName[l.Name] = l.ID
	}
	var ids []int64
	for _, n := range names {
		id, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("unknown label: %s", n)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (o Options) readCommentBody(body, bodyFile string) (string, error) {
	bodyText, err := o.readBody(body, bodyFile)
	if err != nil {
		return "", err
	}
	bodyText = strings.TrimSpace(bodyText)
	if fe := store.ValidateCommentBody(bodyText); fe.Code != "" {
		if bodyText == "" {
			return "", usageError{msg: "--body is required (or --body-file)"}
		}
		return "", fmt.Errorf("invalid comment: %s", fe.Message)
	}
	return bodyText, nil
}

func (o Options) openPage(bf *backendFlags, prefix string, id int64) error {
	if bf.server == "" {
		return usageError{msg: "-w/--web requires --server (or ZATUDAN_SERVER)"}
	}
	return o.openBrowser(strings.TrimSuffix(bf.server, "/") + prefix + fmt.Sprint(id))
}
