// Package services builds and exposes zatudan's application services.
package services

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// Store is the application-wide legacy persistence surface during the
// migration. Resource packages still consume narrower local interfaces; this
// union is the concrete service boundary until Laravel models own persistence.
type Store interface {
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error)
	DeleteWorkspace(context.Context, string) error
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
	UserByID(context.Context, int64) (*store.User, error)

	AuthenticateUser(context.Context, string, string) (*store.User, error)
	CreateUser(context.Context, string, string) (int64, error)
	CreateSession(context.Context, int64, time.Duration) (string, error)
	DeleteSession(context.Context, string) error

	ListLabels(context.Context, int64, string) ([]*store.Label, error)
	ListArchivedLabels(context.Context, int64, string) ([]*store.Label, error)
	GetLabel(context.Context, int64) (*store.Label, error)
	CreateLabel(context.Context, int64, string, store.LabelInput) (int64, error)
	UpdateLabel(context.Context, int64, store.LabelInput) error
	ArchiveLabel(context.Context, int64, bool) error

	ListIssues(context.Context, int64, store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(context.Context, int64) (*store.Issue, error)
	GetIssueInWorkspace(context.Context, int64, int64) (*store.Issue, error)
	CreateIssue(context.Context, int64, store.IssueInput, int64) (int64, error)
	UpdateIssue(context.Context, int64, store.IssueInput) error
	DeleteIssue(context.Context, int64) error
	SetIssueStatus(context.Context, int64, string) error
	ListComments(context.Context, int64) ([]*store.Comment, error)
	GetComment(context.Context, int64, int64) (*store.Comment, error)
	CreateComment(context.Context, int64, string, int64) (int64, error)
	UpdateCommentVersion(context.Context, int64, int64, string, int64) error
	DeleteComment(context.Context, int64, int64) error
	SetCommentHidden(context.Context, int64, int64, string) error

	ListDiscussions(context.Context, int64, store.DiscussionListFilter) ([]*store.Discussion, int, error)
	ListDiscussionCategories(context.Context) ([]*store.DiscussionCategory, error)
	GetDiscussion(context.Context, int64) (*store.Discussion, error)
	DeleteDiscussion(context.Context, int64) error
	CreateDiscussion(context.Context, int64, store.DiscussionInput, int64) (int64, error)
	UpdateDiscussion(context.Context, int64, store.DiscussionInput) error
	ListDiscussionThreads(context.Context, int64) ([]*store.DiscussionThread, error)
	CreateDiscussionThread(context.Context, int64, string, int64) (int64, error)
	CreateDiscussionComment(context.Context, int64, int64, string, int64) (int64, error)
	SetThreadAnswer(context.Context, int64, int64, bool) error
	UpdateDiscussionThreadVersion(context.Context, int64, int64, string, int64) error
	DeleteDiscussionThread(context.Context, int64, int64) error
	SetDiscussionThreadHidden(context.Context, int64, int64, string) error
	UpdateDiscussionCommentVersion(context.Context, int64, int64, int64, string, int64) error
	DeleteDiscussionComment(context.Context, int64, int64, int64) error
	SetDiscussionCommentHidden(context.Context, int64, int64, int64, string) error

	ListPullRequests(context.Context, store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(context.Context, int64) (*store.PullRequest, error)
	CreatePullRequest(context.Context, store.PRInput, int64, func(int64) error) (int64, error)
	UpdatePullRequest(context.Context, int64, store.PRInput) error
	ClosePullRequest(context.Context, int64, string, string) error
	ReopenPullRequest(context.Context, int64) error
	ReserveMerge(context.Context, int64) (int64, error)
	ReleaseMerge(context.Context, int64, int64) error
	MarkMergedWithReservation(context.Context, int64, store.PRMergeInfo, int64) error
	ListPRComments(context.Context, int64) ([]*store.PRComment, error)
	CreatePRComment(context.Context, int64, store.PRCommentInput, int64) (int64, error)
	UpdatePRCommentVersion(context.Context, int64, int64, string, int64) error
	DeletePRComment(context.Context, int64, int64) error
	SetPRCommentHidden(context.Context, int64, int64, string) error
}

type PullRepo interface {
	Refs(context.Context) ([]gitrepo.RefName, error)
	CurrentBranch(context.Context) (string, error)
	NormalizeRef(context.Context, string) (string, error)
	RevParse(context.Context, string) (string, error)
	RevParsePair(context.Context, string, string) (string, string, error)
	Log(context.Context, string, string) ([]gitrepo.Commit, error)
	CheckMergeResolved(context.Context, string, string) (*gitrepo.MergeCheck, error)
	MergeBase(context.Context, string, string) (string, error)
	CheckMerge(context.Context, string, string) (*gitrepo.MergeCheck, error)
	Merge(context.Context, string, string, gitrepo.MergeMethod, string) (*gitrepo.MergeResult, error)
	UpdatePin(context.Context, int64, string) error
	RepairPin(context.Context, int64, string, string) error
	ChangedFiles(context.Context, string, string) ([]gitrepo.FileChange, error)
	Diff(context.Context, string, string, ...string) (string, bool, error)
	Snippet(context.Context, string, string, int, int) (string, int, error)
	PinRepairState(context.Context, int64, string) (bool, string, error)
	PinHead(context.Context, int64, string) error
}

type Services struct {
	Store Store
	Pulls PullRepo
	Hub   *events.Hub
}

type Dependencies struct {
	Store Store
	Pulls PullRepo
	Hub   *events.Hub
}

// New builds application services. Dependencies are still supplied by
// bootstrap because zatudan's SQLite store, git repository, and event hub are
// owned by cmd/zatudan during the strangler migration.
func New(_ *config.Env, _ *laravel.App, deps ...Dependencies) Services {
	var d Dependencies
	if len(deps) > 0 {
		d = deps[0]
	}
	return Services{Store: d.Store, Pulls: d.Pulls, Hub: d.Hub}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
