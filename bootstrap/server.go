package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	laravel "go.laravel.com"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/handlers/compatibility"
	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// ServerDependencies are the runtime startup inputs owned by the command
// boundary. Everything else in the production front controller is application
// composition.
type ServerDependencies struct {
	Database *Database
	Repo     *gitrepo.Repo
	APIToken string
}

// Server is the production HTTP surface: the Laravel application plus the
// compatibility adapters it still delegates to.
type Server struct {
	App     *laravel.App
	Handler http.Handler
}

func NewServer(deps ServerDependencies) (*Server, error) {
	if deps.Database == nil {
		return nil, errors.New("bootstrap: NewServer requires a database")
	}
	// /api/v1 mounts when either credential exists: the shared env token,
	// or at least one per-user api_tokens row. With neither it stays
	// fail-closed. A token issued while the server runs does not remount it —
	// restarting re-evaluates.
	hasAPITokens, err := actions.HasAPITokens(deps.Database.DB.Context(context.Background()))
	if err != nil {
		return nil, fmt.Errorf("check api tokens: %w", err)
	}

	legacy := legacyweb.NewFallback(nil, legacyweb.WithUserResolver(compatibility.CurrentUser))
	infrastructure := MountStatic(MountAPI(
		legacy,
		api.NewLaravel(deps.APIToken, deps.Repo, deps.Database.DB),
		deps.APIToken != "" || hasAPITokens,
	))
	var pullRepo gitrepo.PullOperations
	if deps.Repo != nil {
		pullRepo = deps.Repo
	}
	app, err := NewWithDatabase(infrastructure, pullRepo, deps.Database)
	if err != nil {
		return nil, err
	}
	return &Server{
		App:     app,
		Handler: FrontController(app, infrastructure),
	}, nil
}
