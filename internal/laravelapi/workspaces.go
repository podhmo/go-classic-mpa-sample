// Package laravelapi adapts production Laravel actions and read models to
// the frozen /api/v1 compatibility backend shape.
package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/models"
	workspaceLookup "github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Workspaces struct {
	database *db.DB
}

func NewWorkspaces(database *db.DB) *Workspaces {
	return &Workspaces{database: database}
}

func workspaceModel(ws *models.Workspace) *legacycontract.Workspace {
	if ws == nil {
		return nil
	}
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

func workspaceValue(ws *models.Workspace, err error) (*legacycontract.Workspace, error) {
	if err != nil {
		return nil, err
	}
	return workspaceModel(ws), nil
}

func (s *Workspaces) ListWorkspaces(ctx context.Context) ([]*legacycontract.Workspace, error) {
	workspaces, err := workspaceLookup.List(s.database.Context(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]*legacycontract.Workspace, 0, len(workspaces))
	for _, ws := range workspaces {
		out = append(out, workspaceModel(ws))
	}
	return out, nil
}

func (s *Workspaces) WorkspaceRefBySlug(ctx context.Context, slug string) (*legacycontract.Workspace, error) {
	return workspaceValue(workspaceLookup.RefBySlug(s.database.Context(ctx), slug))
}

func (s *Workspaces) WorkspaceBySlug(ctx context.Context, slug string) (*legacycontract.Workspace, error) {
	return workspaceValue(workspaceLookup.BySlug(s.database.Context(ctx), slug))
}

func (s *Workspaces) CreateWorkspace(ctx context.Context, input legacycontract.WorkspaceInput) (int64, error) {
	workspace, err := actions.CreateWorkspace(s.database.Context(ctx), actions.WorkspaceInput{Slug: input.Slug, Name: input.Name, Description: input.Description})
	if err != nil {
		return 0, err
	}
	return workspace.ID, nil
}

func (s *Workspaces) DeleteWorkspace(ctx context.Context, slug string) error {
	return actions.DeleteWorkspace(s.database.Context(ctx), slug)
}
