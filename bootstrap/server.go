package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	laravel "go.laravel.com"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
)

// ServerDependencies are the runtime startup inputs owned by the command
// boundary. Everything else in the production front controller is application
// composition.
type ServerDependencies struct {
	Database *Database
	Repo     gitrepo.PullOperations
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

	apiEnabled := deps.APIToken != "" || hasAPITokens
	var apiHandler http.Handler
	if apiEnabled {
		apiHandler = api.NewLaravel(deps.APIToken, deps.Repo, deps.Database.DB)
	}
	legacy := fallback.NotFoundHandler(deps.Repo != nil)
	infrastructure := MountStatic(legacy)
	// Laravel owns canonical /api/v1 routing. The stdlib mount remains only
	// on the outer trailing-slash compatibility path, whose frozen behavior
	// predates Laravel's slash normalization.
	trailingInfrastructure := MountAPI(infrastructure, apiHandler, apiEnabled)
	app, err := newWithStartupDependencies(startupDependencies{
		Legacy:   infrastructure,
		Repo:     deps.Repo,
		Database: deps.Database,
		API:      apiHandler,
	}, constructorOverrides{})
	if err != nil {
		return nil, err
	}
	return &Server{
		App:     app,
		Handler: FrontController(app, trailingInfrastructure),
	}, nil
}
