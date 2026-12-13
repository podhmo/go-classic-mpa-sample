// Package cli implements the gh-like command surface of the cmd/zatu
// binary (docs/sketch/ja/cli-and-web-api.md, Phase 1 and 3). The commands
// only know the backend interface: locally it is *store.Store over -db,
// remotely it is *client.Client over /api/v1 (--server/--token).
//
// Command grammar (gh-style):
//
//	zatu issue list|view|create|edit|close|reopen|delete
//	zatu comment create|edit|delete|hide|unhide
//	zatu label list
//	zatu discussion list|view|create|edit|delete
//	zatu discussion comment create|edit|delete|hide|unhide
//	zatu discussion answer N --thread T [--unmark]
//	zatu discussion categories
//	zatu workspace list|create SLUG [--name N] [--description D]|delete SLUG
//	zatu auth token --user NAME | token list | token revoke  (local mode only)
//	zatu api <path> [-X METHOD] [-f k=v]... [-F k=v]...       (remote mode only)
//	zatu completion bash|zsh|fish
//
// Every level accepts -h/--help: it prints that level's usage to stdout
// and exits 0 (a leaf's flag list comes from flag.PrintDefaults).
//
// Exit codes: 0 success / 1 runtime error / 2 usage error.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/podhmo/go-classic-mpa-sample/internal/client"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// backend is the persistence contract the CLI needs — the same "service
// contract" web.Store and api.Store already are (the design memo's 同一契約
// の 2 実装). *store.Store satisfies it directly; *client.Client satisfies
// it over HTTP. Commands never learn which one they are talking to.
//
//declscope:shared
type backend interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
	CreateLabel(ctx context.Context, kind string, in store.LabelInput, master bool) (int64, error)
	ArchiveLabel(ctx context.Context, id int64, archived bool) error

	ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error)
	CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error)
	CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error)
	SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error
	UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string) error
	DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error
	SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error
	UpdateDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64, body string) error
	DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error
	SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error
	ListDiscussionCategories(ctx context.Context) ([]*store.DiscussionCategory, error)

	// Pull requests — workspace-independent (docs/sketch/ja/
	// pull-requests.md §7). `zatu pr` drives these; local mode does the
	// git work itself and calls the store-level verbs, remote mode maps
	// them onto /api/v1/pulls*.
	ListPullRequests(ctx context.Context, f store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*store.PullRequest, error)
	CreatePullRequest(ctx context.Context, in store.PRInput, authorID int64, pin func(int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in store.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	MarkMerged(ctx context.Context, id int64, mi store.PRMergeInfo) error
	ListPRComments(ctx context.Context, prID int64) ([]*store.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, authorID int64) (int64, error)
	UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error

	// Workspace management is unscoped — the same backend serves them
	// regardless of which workspace it was opened for.
	ListWorkspaces(ctx context.Context) ([]*store.Workspace, error)
	CreateWorkspace(ctx context.Context, in store.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
}

// tokenStore is the extra contract "auth token" needs. Token management
// is a local-mode operation: it reads and writes the api_tokens table
// directly instead of going through HTTP, so it needs the concrete
// store, not just backend.
//
//declscope:shared
type tokenStore interface {
	UserByName(ctx context.Context, name string) (*store.User, error)
	CreateAPIToken(ctx context.Context, userID int64) (string, error)
	ListAPITokens(ctx context.Context) ([]*store.APIToken, error)
	DeleteAPIToken(ctx context.Context, token string) error
	DeleteAPITokenByID(ctx context.Context, hash string) error
	Close() error
}

// Options carries the invocation environment. The zero value is usable:
// nil fields fall back to os.Stdout/os.Stderr/os.Stdin, os.Getenv, the real
// store/client constructors, and the platform's browser opener.
//
//declscope:shared
type Options struct {
	Args   []string // argv after the program name; Args[0] is the resource group
	stdout io.Writer
	stderr io.Writer
	stdin  io.Reader
	getenv func(string) string

	// Factory seams for tests (and for keeping package cli independent of
	// *store.Store's concrete type). Defaults hit the real implementations.
	// resolveRepo opens the git repo for local `pr` commands; nil (repo
	// undetected) is the "not a git repository" exit path, an error only
	// for an explicit --repo. Unused in remote mode.
	resolveRepo        func(ctx context.Context, dbPath, repoPath string) (*gitrepo.Repo, error)
	openLocal          func(ctx context.Context, dbPath, ws string) (backend, io.Closer, error)
	openRemote         func(server, token, ws string) (backend, error)
	openTokenStoreFunc func(dbPath string) (tokenStore, error)
	openBrowser        func(url string) error
}

// Exit codes returned by Run.
//
//declscope:shared
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// Run executes the CLI described by o and returns the process exit code.
func Run(ctx context.Context, o Options) int {
	o = o.withDefaults()
	args := o.Args
	if len(args) == 0 || isHelpArg(args[0]) {
		o.printUsage(o.stdout)
		return exitOK
	}
	var err error
	switch args[0] {
	case "issue":
		err = issueCmd(ctx, o, args[1:])
	case "label":
		err = labelCmd(ctx, o, args[1:])
	case "comment":
		err = commentCmd(ctx, o, args[1:])
	case "auth":
		err = authCmd(ctx, o, args[1:])
	case "api":
		err = apiCmd(ctx, o, args[1:])
	case "completion":
		err = completionCmd(ctx, o, args[1:])
	case "pr":
		err = prCmd(ctx, o, args[1:])
	case "discussion":
		err = discussionCmd(ctx, o, args[1:])
	case "workspace":
		err = workspaceCmd(ctx, o, args[1:])
	default:
		err = usageError{msg: fmt.Sprintf("unknown command %q", args[0])}
	}
	if err == nil {
		return exitOK
	}
	if errors.Is(err, errHelp) {
		return exitOK
	}
	if ue, ok := errors.AsType[usageError](err); ok {
		fmt.Fprintf(o.stderr, "Error: %v\n\n", ue.msg)
		if ue.usage != "" {
			fmt.Fprint(o.stderr, ue.usage)
		} else {
			o.printUsage(o.stderr)
		}
		return exitUsage
	}
	fmt.Fprintf(o.stderr, "Error: %v\n", err)
	return exitError
}

func (o Options) withDefaults() Options {
	if o.stdout == nil {
		o.stdout = os.Stdout
	}
	if o.stderr == nil {
		o.stderr = os.Stderr
	}
	if o.stdin == nil {
		o.stdin = os.Stdin
	}
	if o.getenv == nil {
		o.getenv = os.Getenv
	}
	if o.openLocal == nil {
		o.openLocal = func(ctx context.Context, dbPath, ws string) (backend, io.Closer, error) {
			st, err := store.Open(dbPath)
			if err != nil {
				return nil, nil, err
			}
			be, err := st.In(ctx, ws)
			if err != nil {
				st.Close()
				return nil, nil, err
			}
			return be, st, nil
		}
	}
	if o.resolveRepo == nil {
		o.resolveRepo = func(ctx context.Context, dbPath, repoPath string) (*gitrepo.Repo, error) {
			return gitrepo.Resolve(ctx, gitrepo.Options{
				RepoPath: repoPath,
				EnvRepo:  o.getenv("ZATUDAN_REPO"),
				DBPath:   dbPath,
			})
		}
	}
	if o.openRemote == nil {
		o.openRemote = func(server, token, ws string) (backend, error) {
			return client.New(server, token).In(ws), nil
		}
	}
	if o.openTokenStoreFunc == nil {
		o.openTokenStoreFunc = func(dbPath string) (tokenStore, error) {
			return store.Open(dbPath)
		}
	}
	if o.openBrowser == nil {
		o.openBrowser = openBrowser
	}
	return o
}

func (o Options) printUsage(w io.Writer) {
	fmt.Fprint(w, `zatu — gh-style CLI for the zatudan tracker

Usage: zatu <command> [<flags>]

Core commands:
  issue        actionable work: file, read, update, close and reopen issues
  comment      progress notes and corrections on issues
  discussion   questions and open-ended coordination, with threads and answers
  pr           git-backed pull requests and review comments

Supporting commands:
  label        inspect and manage issue/discussion labels
  workspace    inspect and manage isolated tracker workspaces
  auth         issue, list and revoke per-user API tokens (local mode)
  api          raw /api/v1 escape hatch (remote mode)
  completion   print a shell completion script
  help         show this text

Start here:
  zatu issue list --state open
  zatu issue view N --comments
  zatu issue create --title "Implement X" --body-file -
  zatu discussion list --answered no
  zatu discussion view N --comments

Agent coordination:
  Use issues for actionable work. Use discussions for questions and design
  topics whose answer is not yet clear. Add comments for progress, blockers
  and handoffs instead of rewriting history. Read context first with
  "view ... --comments", then write a small explicit update.

  Local mode uses ./zatudan.db by default. Agents coordinating across
  directories should explicitly prepare and share one database, for example:
    mkdir -p "$HOME/.config/zatudan"
    export ZATUDAN_DB="$HOME/.config/zatudan/zatudan.db"
    zatudan -db "$ZATUDAN_DB" init   # once; creates schema/master data
  Pass --db or ZATUDAN_DB to choose another database; pass --workspace for
  an isolated workspace.

Backend selection:
  --server URL   remote mode via /api/v1 (env ZATUDAN_SERVER); requires --token
  --token T      Bearer token for remote mode (env ZATUDAN_TOKEN)
  --db PATH      local mode, direct SQLite access (env ZATUDAN_DB)
  --workspace S  workspace for issue/discussion commands (env ZATUDAN_WORKSPACE, default "default")

Help is hierarchical:
  zatu issue --help             actions and coordination notes for issues
  zatu issue list --help        arguments, flags, examples and notes for one action

Exit codes: 0 ok, 1 error, 2 usage.
`)
}
