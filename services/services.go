// Package services builds and exposes zatudan's application services.
package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
)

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
	Pulls PullRepo
	Hub   *events.Hub
}

type Dependencies struct {
	Pulls PullRepo
	Hub   *events.Hub
}

// New builds application services. Dependencies are still supplied by
// bootstrap because zatudan's git repository and event hub are owned by
// cmd/zatudan during the strangler migration.
func New(_ *config.Env, _ *laravel.App, deps ...Dependencies) Services {
	var d Dependencies
	if len(deps) > 0 {
		d = deps[0]
	}
	return Services{Pulls: d.Pulls, Hub: d.Hub}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
