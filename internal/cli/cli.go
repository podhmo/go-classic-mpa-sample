// Package cli implements the gh-like command surface of the cmd/zatu
// binary (docs/sketch/ja/cli-and-web-api.md, Phase 1 and 3). The commands
// only know resource/role backend contracts: locally they are satisfied by
// *store.ScopedStore over -db, remotely by *client.Client over /api/v1
// (--server/--token).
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
//
//declscope:core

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

// The CLI's persistence contracts are split by resource/role. The same
// scoped implementation usually satisfies several of them — locally
// *store.ScopedStore, remotely *client.Client — but a command only depends
// on the role it uses. Non-versioned comment updates are intentional here:
// they are the CLI's service-level write contract, and the remote client
// maps them onto the API's versioned endpoints without an If-Match
// precondition.

type issueBackend interface {
	ListIssues(ctx context.Context, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
}

// issueCommentBackend is the narrower contract used by `zatu comment`:
// the parent issue is needed for validation/rendering, while writes stay
// confined to comments.
type issueCommentBackend interface {
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
}

//declscope:shared
type labelCatalogBackend interface {
	ListLabels(ctx context.Context, kind string) ([]*store.Label, error)
}

type labelBackend interface {
	labelCatalogBackend
	CreateLabel(ctx context.Context, kind string, in store.LabelInput, master bool) (int64, error)
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
}

type discussionBackend interface {
	ListDiscussions(ctx context.Context, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, in store.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error)
}

// discussionThreadBackend is the narrower contract used by thread/reply and
// answer commands: the parent discussion is needed for validation/rendering,
// while writes stay confined to the thread/reply resource.
type discussionThreadBackend interface {
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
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
}

//declscope:shared
type discussionCategoryBackend interface {
	ListDiscussionCategories(ctx context.Context) ([]*store.DiscussionCategory, error)
}

//declscope:shared
type pullRequestBackend interface {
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
}

type workspaceBackend interface {
	ListWorkspaces(ctx context.Context) ([]*store.Workspace, error)
	CreateWorkspace(ctx context.Context, in store.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
}

// pullRequestRemote is the remote service surface used by `zatu pr` for
// operations that are not plain persistence: server-side diff/markdown
// rendering, merge execution and pin repair. *client.Client satisfies it;
// local mode does not.
//
//declscope:shared
type pullRequestRemote interface {
	PullView(ctx context.Context, id int64) (*client.PullView, error)
	PullMarkdown(ctx context.Context, id int64) (string, error)
	PullDiffWithTruncation(ctx context.Context, id int64) (string, bool, error)
	CreatePullRequest(ctx context.Context, in store.PRInput, authorID int64, pin func(int64) error) (int64, error)
	SetPullStatus(ctx context.Context, id int64, status string) error
	MergePullRequest(ctx context.Context, id int64, method, message string) (*store.PullRequest, error)
	RepairPullRequestPin(ctx context.Context, id int64) (*store.PullRequest, error)
	CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, authorID int64) (int64, error)
}

// backendSet is the composition product returned by backend factories. It is
// a struct of narrow roles rather than one provider-shaped interface, so a
// test or alternate implementation can supply only the resource a command
// uses.
//
//declscope:shared
type backendSet struct {
	issues            issueBackend
	issueComments     issueCommentBackend
	labels            labelBackend
	discussions       discussionBackend
	discussionThreads discussionThreadBackend
	categories        discussionCategoryBackend
	pullRequests      pullRequestBackend
	workspaces        workspaceBackend

	// Remote is the remote service client for PR operations that are not
	// plain backend persistence (diff, merge, repair).
	// It is nil in local mode.
	remote pullRequestRemote
}

// backendUnion expands one scoped implementation into the composition
// product. The parameter is intentionally the union of the role interfaces:
// it is used only by factories, never by command implementations.
type backendUnion interface {
	issueBackend
	issueCommentBackend
	labelBackend
	discussionBackend
	discussionThreadBackend
	discussionCategoryBackend
	pullRequestBackend
	workspaceBackend
}

func newBackendSet(be backendUnion) backendSet {
	return backendSet{
		issues:            be,
		issueComments:     be,
		labels:            be,
		discussions:       be,
		discussionThreads: be,
		categories:        be,
		pullRequests:      be,
		workspaces:        be,
	}
}

// localBackendSet opens the workspace-scoped local backend and, when as is
// non-empty, provisions that display user eagerly. Provisioning on backend
// open keeps every write path uniform; the user row is created at most once
// per shared database.
//
//declscope:shared(test)
func localBackendSet(ctx context.Context, st *store.Store, ws, as string) (backendSet, error) {
	scoped, err := st.In(ctx, ws)
	if err != nil {
		return backendSet{}, err
	}
	bs := newBackendSet(scoped)
	if as == "" {
		return bs, nil
	}
	u, err := st.EnsureDisplayUser(ctx, as)
	if err != nil {
		return backendSet{}, err
	}
	return bs.withAuthor(u.ID), nil
}

// withAuthor replaces the create-side roles with thin decorators that use
// the local display user instead of the anonymous zero author passed by the
// commands. Reads and moderation updates pass through unchanged.
func (bs backendSet) withAuthor(authorID int64) backendSet {
	bs.issues = issueBackendWithAuthor{bs.issues, authorID}
	bs.issueComments = issueCommentBackendWithAuthor{bs.issueComments, authorID}
	bs.discussions = discussionBackendWithAuthor{bs.discussions, authorID}
	bs.discussionThreads = discussionThreadBackendWithAuthor{bs.discussionThreads, authorID}
	bs.pullRequests = pullRequestBackendWithAuthor{bs.pullRequests, authorID}
	return bs
}

type issueBackendWithAuthor struct {
	issueBackend
	authorID int64
}

func (b issueBackendWithAuthor) CreateIssue(ctx context.Context, in store.IssueInput, _ int64) (int64, error) {
	return b.issueBackend.CreateIssue(ctx, in, b.authorID)
}

type issueCommentBackendWithAuthor struct {
	issueCommentBackend
	authorID int64
}

func (b issueCommentBackendWithAuthor) CreateComment(ctx context.Context, issueID int64, body string, _ int64) (int64, error) {
	return b.issueCommentBackend.CreateComment(ctx, issueID, body, b.authorID)
}

type discussionBackendWithAuthor struct {
	discussionBackend
	authorID int64
}

func (b discussionBackendWithAuthor) CreateDiscussion(ctx context.Context, in store.DiscussionInput, _ int64) (int64, error) {
	return b.discussionBackend.CreateDiscussion(ctx, in, b.authorID)
}

type discussionThreadBackendWithAuthor struct {
	discussionThreadBackend
	authorID int64
}

func (b discussionThreadBackendWithAuthor) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, _ int64) (int64, error) {
	return b.discussionThreadBackend.CreateDiscussionThread(ctx, discussionID, body, b.authorID)
}

func (b discussionThreadBackendWithAuthor) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, _ int64) (int64, error) {
	return b.discussionThreadBackend.CreateDiscussionComment(ctx, discussionID, threadID, body, b.authorID)
}

type pullRequestBackendWithAuthor struct {
	pullRequestBackend
	authorID int64
}

func (b pullRequestBackendWithAuthor) CreatePullRequest(ctx context.Context, in store.PRInput, _ int64, pin func(int64) error) (int64, error) {
	return b.pullRequestBackend.CreatePullRequest(ctx, in, b.authorID, pin)
}

func (b pullRequestBackendWithAuthor) CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, _ int64) (int64, error) {
	return b.pullRequestBackend.CreatePRComment(ctx, prID, in, b.authorID)
}

// tokenStore is the extra contract "auth token" needs. Token management
// is a local-mode operation: it reads and writes the api_tokens table
// directly instead of going through HTTP, so it needs the concrete
// store, not just the resource backends.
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
	openLocal          func(ctx context.Context, dbPath, ws, as string) (backendSet, io.Closer, error)
	openRemote         func(server, token, ws string) (backendSet, error)
	openTokenStoreFunc func(dbPath string) (tokenStore, error)
	openBrowser        func(url string) error
}

// Exit codes returned by Run.
//
//declscope:shared(test)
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
		o.openLocal = func(ctx context.Context, dbPath, ws, as string) (backendSet, io.Closer, error) {
			st, err := store.Open(dbPath)
			if err != nil {
				return backendSet{}, nil, err
			}
			be, err := localBackendSet(ctx, st, ws, as)
			if err != nil {
				st.Close()
				return backendSet{}, nil, err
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
		o.openRemote = func(server, token, ws string) (backendSet, error) {
			c := client.New(server, token).In(ws)
			be := newBackendSet(c)
			be.remote = c
			return be, nil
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
  an isolated workspace. In local mode, pass --as or set ZATUDAN_AS to record
  writes under a display name instead of anonymous.

Backend selection:
  --server URL   remote mode via /api/v1 (env ZATUDAN_SERVER); requires --token
  --token T      Bearer token for remote mode (env ZATUDAN_TOKEN)
  --db PATH      local mode, direct SQLite access (env ZATUDAN_DB)
  --as NAME      display name for local-mode writes (env ZATUDAN_AS)
  --workspace S  workspace for issue/discussion commands (env ZATUDAN_WORKSPACE, default "default")

Help is hierarchical:
  zatu issue --help             actions and coordination notes for issues
  zatu issue list --help        arguments, flags, examples and notes for one action

Exit codes: 0 ok, 1 error, 2 usage.
`)
}
