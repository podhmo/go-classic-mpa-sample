// Package services builds and exposes zatudan's application services.
package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
)

type Services struct {
	Pulls gitrepo.PullOperations
	Hub   *events.Hub
}

// New builds application services. The event hub is shared in-process state
// owned by the application; bootstrap still injects the optional pull repo
// because resolving it is part of zatudan's CLI startup contract.
func New(_ *config.Env, _ *laravel.App) Services {
	return Services{Hub: events.NewHub()}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
