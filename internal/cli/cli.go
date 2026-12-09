// Package cli implements the gh-like command surface of the cmd/zatu
// binary (docs/sketch/ja/cli-and-web-api.md, Phase 1 and 3). The commands
// only know the Backend interface: locally it is production model/action
// persistence over -db, remotely it is *client.Client over /api/v1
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

	laraveldb "go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/client"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	workspaceLookup "github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

// Backend is the persistence contract the CLI needs — the same frozen
// service contract web.Store and api.Store already are (the design memo's
// 同一契約 の 2 実装). *client.Client satisfies it over HTTP, while the
// production local backend below implements it through Laravel models,
// loads, and actions. Commands never learn which one they are talking to.
type Backend interface {
	ListIssues(ctx context.Context, f legacycontract.ListFilter) ([]*legacycontract.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*legacycontract.Issue, error)
	CreateIssue(ctx context.Context, in legacycontract.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in legacycontract.IssueInput) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*legacycontract.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, kind string) ([]*legacycontract.Label, error)
	CreateLabel(ctx context.Context, kind string, in legacycontract.LabelInput, master bool) (int64, error)
	ArchiveLabel(ctx context.Context, id int64, archived bool) error

	ListDiscussions(ctx context.Context, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*legacycontract.Discussion, error)
	CreateDiscussion(ctx context.Context, in legacycontract.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in legacycontract.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*legacycontract.DiscussionThread, error)
	CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error)
	CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error)
	SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error
	UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string) error
	DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error
	SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error
	UpdateDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64, body string) error
	DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error
	SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error
	ListDiscussionCategories(ctx context.Context) ([]*legacycontract.DiscussionCategory, error)

	// Pull requests — workspace-independent (docs/sketch/ja/
	// pull-requests.md §7). `zatu pr` drives these; local mode does the
	// git work itself and calls the store-level verbs, remote mode maps
	// them onto /api/v1/pulls*.
	ListPullRequests(ctx context.Context, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*legacycontract.PullRequest, error)
	CreatePullRequest(ctx context.Context, in legacycontract.PRInput, authorID int64, pin func(int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in legacycontract.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	MarkMerged(ctx context.Context, id int64, mi legacycontract.PRMergeInfo) error
	ListPRComments(ctx context.Context, prID int64) ([]*legacycontract.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in legacycontract.PRCommentInput, authorID int64) (int64, error)
	UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error

	// Workspace management is unscoped — the same backend serves them
	// regardless of which workspace it was opened for.
	ListWorkspaces(ctx context.Context) ([]*legacycontract.Workspace, error)
	CreateWorkspace(ctx context.Context, in legacycontract.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
}

// localBackend implements the CLI's frozen backend contract through
// production Laravel loads/actions on one SQLite pool opened by the Laravel
// driver. It intentionally has no legacy store fallback: every Backend
// method is implemented here so mixed writes share the production semantics.
type localBackend struct {
	conn *laraveldb.DB
	wsID int64
}

func (b localBackend) ListIssues(ctx context.Context, f legacycontract.ListFilter) ([]*legacycontract.Issue, int, error) {
	issues, total, err := issueload.ListIssues(b.conn.Context(ctx), b.wsID, legacyconv.IssueFilter(f))
	return legacyconv.Issues(issues), total, err
}

func (b localBackend) GetIssue(ctx context.Context, id int64) (*legacycontract.Issue, error) {
	issue, err := issueload.IssueInWorkspace(b.conn.Context(ctx), b.wsID, id)
	return legacyconv.Issue(issue), err
}

func (b localBackend) ListComments(ctx context.Context, issueID int64) ([]*legacycontract.Comment, error) {
	if _, err := b.GetIssue(ctx, issueID); err != nil {
		return nil, err
	}
	comments, err := issueload.ListComments(b.conn.Context(ctx), issueID)
	return legacyconv.Comments(comments), err
}

func (b localBackend) ListLabels(ctx context.Context, kind string) ([]*legacycontract.Label, error) {
	labels, err := labelload.Visible(b.conn.Context(ctx), b.wsID, kind, false)
	if err != nil {
		return nil, err
	}
	out := make([]*legacycontract.Label, 0, len(labels))
	for _, label := range labels {
		out = append(out, cliLegacyLabel(label))
	}
	return out, nil
}

func cliLegacyLabel(label *models.Label) *legacycontract.Label {
	var workspaceID int64
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return &legacycontract.Label{ID: label.ID, WorkspaceID: workspaceID, Kind: label.Kind, Name: label.Name, Color: label.Color, Version: label.Version, Archived: label.Archived}
}

func (b localBackend) CreateLabel(ctx context.Context, kind string, in legacycontract.LabelInput, master bool) (int64, error) {
	wsID := b.wsID
	if master {
		wsID = 0
	}
	label, err := actions.CreateLabel(b.conn.Context(ctx), wsID, kind, actions.LabelInput{Name: in.Name, Color: in.Color, ExpectedVersion: in.ExpectedVersion})
	if err != nil {
		return 0, err
	}
	return label.ID, nil
}

func (b localBackend) ArchiveLabel(ctx context.Context, id int64, archived bool) error {
	if b.wsID != 0 {
		label, err := labelload.ByID(b.conn.Context(ctx), id)
		if err != nil {
			return err
		}
		if label.WorkspaceID != nil && *label.WorkspaceID != b.wsID {
			return legacycontract.ErrNotFound
		}
	}
	return actions.ArchiveLabel(b.conn.Context(ctx), id, archived)
}

func (b localBackend) ListDiscussions(ctx context.Context, f legacycontract.DiscussionListFilter) ([]*legacycontract.Discussion, int, error) {
	discussions, total, err := discussionload.ListDiscussions(b.conn.Context(ctx), b.wsID, legacyconv.DiscussionFilter(f))
	return legacyconv.Discussions(discussions), total, err
}

func (b localBackend) GetDiscussion(ctx context.Context, id int64) (*legacycontract.Discussion, error) {
	discussion, err := discussionload.DiscussionInWorkspace(b.conn.Context(ctx), b.wsID, id)
	return legacyconv.Discussion(discussion), err
}

func (b localBackend) ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*legacycontract.DiscussionThread, error) {
	_, threads, err := discussionload.DetailInWorkspace(b.conn.Context(ctx), b.wsID, discussionID)
	return legacyconv.DiscussionThreads(threads), err
}

func (b localBackend) ListDiscussionCategories(ctx context.Context) ([]*legacycontract.DiscussionCategory, error) {
	categories, err := discussionload.ListCategories(b.conn.Context(ctx))
	return legacyconv.DiscussionCategories(categories), err
}

func (b localBackend) CreateIssue(ctx context.Context, in legacycontract.IssueInput, authorID int64) (int64, error) {
	issue, err := actions.CreateIssue(b.conn.Context(ctx), b.wsID, legacyconv.IssueInput(in), authorID)
	if err != nil {
		return 0, err
	}
	return issue.ID, nil
}

func (b localBackend) UpdateIssue(ctx context.Context, id int64, in legacycontract.IssueInput) error {
	if _, err := b.GetIssue(ctx, id); err != nil {
		return err
	}
	return actions.UpdateIssue(b.conn.Context(ctx), id, legacyconv.IssueInput(in))
}

func (b localBackend) SetIssueStatus(ctx context.Context, id int64, status string) error {
	if _, err := b.GetIssue(ctx, id); err != nil {
		return err
	}
	return actions.SetIssueStatus(b.conn.Context(ctx), id, status)
}

func (b localBackend) DeleteIssue(ctx context.Context, id int64) error {
	if _, err := b.GetIssue(ctx, id); err != nil {
		return err
	}
	return actions.DeleteIssue(b.conn.Context(ctx), id)
}

func (b localBackend) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	if _, err := b.GetIssue(ctx, issueID); err != nil {
		return 0, err
	}
	comment, err := actions.CreateComment(b.conn.Context(ctx), issueID, body, authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (b localBackend) UpdateComment(ctx context.Context, issueID, commentID int64, body string) error {
	if _, err := b.GetIssue(ctx, issueID); err != nil {
		return err
	}
	return actions.UpdateComment(b.conn.Context(ctx), issueID, commentID, body, 0)
}

func (b localBackend) DeleteComment(ctx context.Context, issueID, commentID int64) error {
	if _, err := b.GetIssue(ctx, issueID); err != nil {
		return err
	}
	return actions.DeleteComment(b.conn.Context(ctx), issueID, commentID)
}

func (b localBackend) SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	if _, err := b.GetIssue(ctx, issueID); err != nil {
		return err
	}
	return actions.SetCommentHidden(b.conn.Context(ctx), issueID, commentID, reason)
}

func (b localBackend) CreateDiscussion(ctx context.Context, in legacycontract.DiscussionInput, authorID int64) (int64, error) {
	discussion, err := actions.CreateDiscussion(b.conn.Context(ctx), b.wsID, legacyconv.DiscussionInput(in), authorID)
	if err != nil {
		return 0, err
	}
	return discussion.ID, nil
}

func (b localBackend) UpdateDiscussion(ctx context.Context, id int64, in legacycontract.DiscussionInput) error {
	if _, err := b.GetDiscussion(ctx, id); err != nil {
		return err
	}
	return actions.UpdateDiscussion(b.conn.Context(ctx), id, legacyconv.DiscussionInput(in))
}

func (b localBackend) DeleteDiscussion(ctx context.Context, id int64) error {
	if _, err := b.GetDiscussion(ctx, id); err != nil {
		return err
	}
	return actions.DeleteDiscussion(b.conn.Context(ctx), id)
}

func (b localBackend) CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error) {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	thread, err := actions.CreateDiscussionThread(b.conn.Context(ctx), discussionID, body, authorID)
	if err != nil {
		return 0, err
	}
	return thread.ID, nil
}

func (b localBackend) CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error) {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return 0, err
	}
	reply, err := actions.CreateDiscussionReply(b.conn.Context(ctx), discussionID, threadID, body, authorID)
	if err != nil {
		return 0, err
	}
	return reply.ID, nil
}

func (b localBackend) SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.SetThreadAnswer(b.conn.Context(ctx), discussionID, threadID, answer)
}

func (b localBackend) UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.UpdateDiscussionThread(b.conn.Context(ctx), discussionID, threadID, body, 0)
}

func (b localBackend) DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.DeleteDiscussionThread(b.conn.Context(ctx), discussionID, threadID)
}

func (b localBackend) SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.SetDiscussionThreadHidden(b.conn.Context(ctx), discussionID, threadID, reason)
}

func (b localBackend) UpdateDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64, body string) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.UpdateDiscussionReply(b.conn.Context(ctx), discussionID, threadID, commentID, body, 0)
}

func (b localBackend) DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.DeleteDiscussionReply(b.conn.Context(ctx), discussionID, threadID, commentID)
}

func (b localBackend) SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error {
	if _, err := b.GetDiscussion(ctx, discussionID); err != nil {
		return err
	}
	return actions.SetDiscussionReplyHidden(b.conn.Context(ctx), discussionID, threadID, commentID, reason)
}

func (b localBackend) ListPullRequests(ctx context.Context, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error) {
	pulls, total, err := pullload.ListPullRequests(b.conn.Context(ctx), legacyconv.PullFilter(f))
	return legacyconv.Pulls(pulls), total, err
}

func (b localBackend) GetPullRequest(ctx context.Context, id int64) (*legacycontract.PullRequest, error) {
	pull, err := pullload.PullByID(b.conn.Context(ctx), id)
	return legacyconv.Pull(pull), err
}

func (b localBackend) ListPRComments(ctx context.Context, prID int64) ([]*legacycontract.PRComment, error) {
	if _, err := b.GetPullRequest(ctx, prID); err != nil {
		return nil, err
	}
	comments, err := pullload.ListComments(b.conn.Context(ctx), prID)
	return legacyconv.PullComments(comments), err
}

func (b localBackend) CreatePullRequest(ctx context.Context, in legacycontract.PRInput, authorID int64, pin func(int64) error) (int64, error) {
	return actions.CreatePull(b.conn.Context(ctx), legacyconv.PullInput(in), authorID, pin)
}

func (b localBackend) UpdatePullRequest(ctx context.Context, id int64, in legacycontract.PRInput) error {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return err
	}
	return actions.UpdatePull(b.conn.Context(ctx), id, legacyconv.PullInput(in))
}

func (b localBackend) DeletePullRequest(ctx context.Context, id int64) error {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return err
	}
	return actions.DeletePull(b.conn.Context(ctx), id)
}

func (b localBackend) ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return err
	}
	return actions.ClosePullRecord(b.conn.Context(ctx), id, headSHA, mergeBaseSHA)
}

func (b localBackend) ReopenPullRequest(ctx context.Context, id int64) error {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return err
	}
	return actions.ReopenPull(b.conn.Context(ctx), id)
}

func (b localBackend) MarkMerged(ctx context.Context, id int64, mi legacycontract.PRMergeInfo) error {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return err
	}
	return actions.MarkMerged(b.conn.Context(ctx), id, legacyconv.PullMergeInfo(mi))
}

func (b localBackend) ReserveMerge(ctx context.Context, id int64) (int64, error) {
	if _, err := b.GetPullRequest(ctx, id); err != nil {
		return 0, err
	}
	return actions.ReservePullMerge(b.conn.Context(ctx), id)
}

func (b localBackend) ReleaseMerge(ctx context.Context, id int64, token int64) error {
	return actions.ReleasePullMerge(b.conn.Context(ctx), id, token)
}

func (b localBackend) MarkMergedWithReservation(ctx context.Context, id int64, mi legacycontract.PRMergeInfo, token int64) error {
	return actions.MarkPullMergedWithReservation(b.conn.Context(ctx), id, legacyconv.PullMergeInfo(mi), token)
}

func (b localBackend) CreatePRComment(ctx context.Context, prID int64, in legacycontract.PRCommentInput, authorID int64) (int64, error) {
	if _, err := b.GetPullRequest(ctx, prID); err != nil {
		return 0, err
	}
	comment, err := actions.CreatePRComment(b.conn.Context(ctx), prID, legacyconv.PullCommentInput(in), authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (b localBackend) UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error {
	if _, err := b.GetPullRequest(ctx, prID); err != nil {
		return err
	}
	return actions.UpdatePRComment(b.conn.Context(ctx), prID, commentID, body, 0)
}

func (b localBackend) DeletePRComment(ctx context.Context, prID, commentID int64) error {
	if _, err := b.GetPullRequest(ctx, prID); err != nil {
		return err
	}
	return actions.DeletePRComment(b.conn.Context(ctx), prID, commentID)
}

func (b localBackend) SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error {
	if _, err := b.GetPullRequest(ctx, prID); err != nil {
		return err
	}
	return actions.SetPRCommentHidden(b.conn.Context(ctx), prID, commentID, reason)
}

func (b localBackend) ListWorkspaces(ctx context.Context) ([]*legacycontract.Workspace, error) {
	workspaces, err := workspaceLookup.List(b.conn.Context(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]*legacycontract.Workspace, 0, len(workspaces))
	for _, ws := range workspaces {
		out = append(out, cliLegacyWorkspace(ws))
	}
	return out, nil
}

func cliLegacyWorkspace(ws *models.Workspace) *legacycontract.Workspace {
	return &legacycontract.Workspace{
		ID:              ws.ID,
		Slug:            ws.Slug,
		Name:            ws.Name,
		Description:     ws.Description,
		CreatedAt:       ws.CreatedAt,
		IssueCount:      ws.IssuesCount,
		DiscussionCount: ws.DiscussionsCount,
	}
}

func (b localBackend) CreateWorkspace(ctx context.Context, in legacycontract.WorkspaceInput) (int64, error) {
	workspace, err := actions.CreateWorkspace(b.conn.Context(ctx), actions.WorkspaceInput{Slug: in.Slug, Name: in.Name, Description: in.Description})
	if err != nil {
		return 0, err
	}
	return workspace.ID, nil
}

func (b localBackend) DeleteWorkspace(ctx context.Context, slug string) error {
	return actions.DeleteWorkspace(b.conn.Context(ctx), slug)
}

type localTokenStore struct {
	conn *laraveldb.DB
}

func (s localTokenStore) UserByName(ctx context.Context, name string) (*legacycontract.User, error) {
	user, err := actions.UserByName(s.conn.Context(ctx), name)
	if err != nil {
		return nil, err
	}
	return legacyconv.User(user), nil
}

func cliLegacyUser(user *models.User) *legacycontract.User {
	if user == nil {
		return nil
	}
	return &legacycontract.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func (s localTokenStore) CreateAPIToken(ctx context.Context, userID int64) (string, error) {
	return actions.CreateAPIToken(s.conn.Context(ctx), userID)
}

func (s localTokenStore) ListAPITokens(ctx context.Context) ([]*legacycontract.APIToken, error) {
	tokens, err := actions.ListAPITokens(s.conn.Context(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]*legacycontract.APIToken, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, &legacycontract.APIToken{ID: token.ID, CreatedAt: token.CreatedAt, User: legacyconv.User(token.User)})
	}
	return out, nil
}

func (s localTokenStore) DeleteAPIToken(ctx context.Context, token string) error {
	return actions.DeleteAPIToken(s.conn.Context(ctx), token)
}

func (s localTokenStore) DeleteAPITokenByID(ctx context.Context, hash string) error {
	return actions.DeleteAPITokenByID(s.conn.Context(ctx), hash)
}

func (s localTokenStore) Close() error {
	return s.conn.Close()
}

// TokenStore is the extra contract "auth token" needs. Token management
// is a local-mode operation: it reads and writes the api_tokens table
// directly instead of going through HTTP, so it needs the concrete
// store, not just Backend.
type TokenStore interface {
	UserByName(ctx context.Context, name string) (*legacycontract.User, error)
	CreateAPIToken(ctx context.Context, userID int64) (string, error)
	ListAPITokens(ctx context.Context) ([]*legacycontract.APIToken, error)
	DeleteAPIToken(ctx context.Context, token string) error
	DeleteAPITokenByID(ctx context.Context, hash string) error
	Close() error
}

// Options carries the invocation environment. The zero value is usable:
// nil fields fall back to os.Stdout/os.Stderr/os.Stdin, os.Getenv, the real
// local/remote backend constructors, and the platform's browser opener.
type Options struct {
	Args   []string // argv after the program name; Args[0] is the resource group
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
	Getenv func(string) string

	// Factory seams for tests. Defaults hit the real implementations.
	// ResolveRepo opens the git repo for local `pr` commands; nil (repo
	// undetected) is the "not a git repository" exit path, an error only
	// for an explicit --repo. Unused in remote mode.
	ResolveRepo    func(ctx context.Context, dbPath, repoPath string) (*gitrepo.Repo, error)
	OpenLocal      func(ctx context.Context, dbPath, ws string) (Backend, io.Closer, error)
	OpenRemote     func(server, token, ws string) (Backend, error)
	OpenTokenStore func(dbPath string) (TokenStore, error)
	OpenBrowser    func(url string) error
}

// Exit codes returned by Run.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Run executes the CLI described by o and returns the process exit code.
func Run(ctx context.Context, o Options) int {
	o = o.withDefaults()
	args := o.Args
	if len(args) == 0 || isHelpArg(args[0]) {
		o.printUsage(o.Stdout)
		return ExitOK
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
		return ExitOK
	}
	if errors.Is(err, errHelp) {
		return ExitOK
	}
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintf(o.Stderr, "Error: %v\n\n", ue.msg)
		o.printUsage(o.Stderr)
		return ExitUsage
	}
	fmt.Fprintf(o.Stderr, "Error: %v\n", err)
	return ExitError
}

// usageError marks misuse (bad flags, missing args) — exit 2 with usage.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// errHelp means -h/--help was passed and the relevant help text was
// already printed; Run maps it to a clean exit rather than an error.
var errHelp = errors.New("cli: help requested")

// isHelpArg reports whether s asks for help at any command level.
func isHelpArg(s string) bool {
	return s == "help" || s == "--help" || s == "-h"
}

// prepareLocalDatabase applies the same Laravel-owned schema and master-data
// preparation as the server to a database opened directly by the CLI. The legacy store used to
// be opened only for this migration side effect (and for an embedded fallback
// that every method now overrides); legacy sessions are no longer repaired or
// swept here because production browser auth uses laravel_sessions.
func prepareLocalDatabase(ctx context.Context, database *laraveldb.DB) error {
	if _, err := (laraveldb.Migrator{DB: database, Migrations: migrations.All}).Migrate(ctx); err != nil {
		return err
	}
	return seeders.EnsureMasterData(database.Context(ctx))
}

func (o Options) withDefaults() Options {
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.Stdin == nil {
		o.Stdin = os.Stdin
	}
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.OpenLocal == nil {
		o.OpenLocal = func(ctx context.Context, dbPath, ws string) (Backend, io.Closer, error) {
			database, err := laraveldb.Open(laraveldb.Config{URL: "sqlite:" + dbPath}, sqlite.Driver)
			if err != nil {
				return nil, nil, err
			}
			if err := prepareLocalDatabase(ctx, database); err != nil {
				database.Close()
				return nil, nil, err
			}
			wsID := int64(0)
			if ws != "" {
				workspace, err := workspaceLookup.RefBySlug(database.Context(ctx), ws)
				if err != nil {
					database.Close()
					return nil, nil, err
				}
				wsID = workspace.ID
			}
			return localBackend{conn: database, wsID: wsID}, database, nil
		}
	}
	if o.ResolveRepo == nil {
		o.ResolveRepo = func(ctx context.Context, dbPath, repoPath string) (*gitrepo.Repo, error) {
			return gitrepo.Resolve(ctx, gitrepo.Options{
				RepoPath: repoPath,
				EnvRepo:  o.Getenv("ZATUDAN_REPO"),
				DBPath:   dbPath,
			})
		}
	}
	if o.OpenRemote == nil {
		o.OpenRemote = func(server, token, ws string) (Backend, error) {
			return client.New(server, token).In(ws), nil
		}
	}
	if o.OpenTokenStore == nil {
		o.OpenTokenStore = func(dbPath string) (TokenStore, error) {
			database, err := laraveldb.Open(laraveldb.Config{URL: "sqlite:" + dbPath}, sqlite.Driver)
			if err != nil {
				return nil, err
			}
			if err := prepareLocalDatabase(context.Background(), database); err != nil {
				database.Close()
				return nil, err
			}
			return localTokenStore{conn: database}, nil
		}
	}
	if o.OpenBrowser == nil {
		o.OpenBrowser = openBrowser
	}
	return o
}

func (o Options) printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: zatu <command> [<flags>]

Commands:
  issue list|view|create|edit|close|reopen|delete
  pr list|view|diff|create|edit|close|reopen|merge|repair-pin|delete
  pr comment create|edit|delete|hide|unhide
  comment create|edit|delete|hide|unhide
  label list [--kind issue|discussion]
  label create NAME --color HEX [--kind K] [--shared]
  label delete NAME [--kind K]   archives the label (still shown on existing issues)
  discussion list|view|create|edit|delete
  discussion comment create|edit|delete|hide|unhide
  discussion answer N --thread T [--unmark]
  discussion categories          list categories (--category slugs)
  auth token --user NAME     issue a per-user API token (local mode only)
  auth token list [--user NAME]      list issued tokens (local mode only)
  auth token revoke (ID|--token T)   revoke a token (local mode only)
  workspace list             list workspaces
  workspace create SLUG      create a workspace [--name N] [--description D]
  workspace delete SLUG      delete a workspace and its contents
  api <path>                 raw call to /api/v1 (remote mode only)
                             [-X METHOD] [-f name=value]... [-F name=value]...
  completion bash|zsh|fish   print a shell completion script
  help                       show this text

Every level accepts -h/--help: "zatu issue --help" lists a group's actions,
"zatu issue list --help" prints one action's arguments and flags.

Backend selection:
  --server URL   remote mode via /api/v1 (env ZATUDAN_SERVER); requires --token
  --token T      Bearer token for remote mode (env ZATUDAN_TOKEN)
  --db PATH      local mode, direct SQLite access (env ZATUDAN_DB, default zatudan.db)
  --workspace S  workspace for issue/discussion commands (env ZATUDAN_WORKSPACE, default "default")

Exit codes: 0 ok, 1 error, 2 usage.
`)
}

// backendFlags are the flags every resource command accepts. They are
// defined per-leaf-command flagset because flag.Parse stops at the first
// positional argument — `zatu issue list --db x` must parse --db itself.
type backendFlags struct {
	db     string
	server string
	token  string
	ws     string
}

func (o Options) addBackendFlags(fs *flag.FlagSet) *backendFlags {
	b := &backendFlags{}
	fs.StringVar(&b.db, "db", o.Getenv("ZATUDAN_DB"), "SQLite database file for local mode (env ZATUDAN_DB, default zatudan.db)")
	fs.StringVar(&b.server, "server", o.Getenv("ZATUDAN_SERVER"), "server base URL for remote mode (env ZATUDAN_SERVER)")
	fs.StringVar(&b.token, "token", o.Getenv("ZATUDAN_TOKEN"), "Bearer token for remote mode (env ZATUDAN_TOKEN)")
	fs.StringVar(&b.ws, "workspace", o.Getenv("ZATUDAN_WORKSPACE"), `workspace slug for issue/discussion commands (env ZATUDAN_WORKSPACE, default "default")`)
	return b
}

// dbPath resolves the local database path, defaulting to zatudan.db like
// the server's -db flag.
// wsSlug resolves the workspace scope, defaulting to "default" — the one
// every fresh database starts with.
func (b *backendFlags) wsSlug() string {
	if b.ws == "" {
		return legacycontract.DefaultWorkspaceSlug
	}
	return b.ws
}

func (b *backendFlags) dbPath() string {
	if b.db == "" {
		return "zatudan.db"
	}
	return b.db
}

// backend opens the Backend for the given flags: --server/ZATUDAN_SERVER
// selects remote mode, anything else opens the local database. The
// returned io.Closer is nil for remote backends.
func (o Options) backend(ctx context.Context, b *backendFlags) (Backend, io.Closer, error) {
	return o.backendIn(ctx, b, b.wsSlug())
}

// backendIn opens the Backend scoped to an explicit workspace slug; ws==""
// means unscoped (workspace management verbs must work even when no
// workspace exists — e.g. after deleting default).
func (o Options) backendIn(ctx context.Context, b *backendFlags, ws string) (Backend, io.Closer, error) {
	if b.server != "" {
		warnPlaintext(o.Stderr, b.server, b.token)
		be, err := o.OpenRemote(b.server, b.token, ws)
		return be, nil, err
	}
	return o.OpenLocal(ctx, b.dbPath(), ws)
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
			return nil, usageError{msg: err.Error()}
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		if len(positional) > allow {
			return nil, usageError{msg: fmt.Sprintf("unexpected arguments: %s", strings.Join(positional[allow:], " "))}
		}
		args = rest[1:]
	}
	return positional, nil
}

// printLeafUsage writes one leaf command's usage line plus its flag set
// (the flag definitions are the source of truth — no duplicated flag
// lists in help strings). The flag package's own "Usage of ..." header
// stays on io.Discard; this replaces it.
func (o Options) printLeafUsage(fs *flag.FlagSet, argHint string) {
	fmt.Fprintf(o.Stdout, "usage: zatu %s", fs.Name())
	if argHint != "" {
		fmt.Fprintf(o.Stdout, " %s", argHint)
	}
	fmt.Fprint(o.Stdout, " [flags]\n\noptions:\n")
	fs.SetOutput(o.Stdout)
	fs.PrintDefaults()
	fs.SetOutput(io.Discard)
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
		data, err = io.ReadAll(o.Stdin)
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
func resolveLabelIDs(ctx context.Context, b Backend, kind string, names []string) ([]int64, error) {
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
