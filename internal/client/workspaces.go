// Workspace management — unscoped like labels; the returned Workspace's
// Slug is what In() scopes a client to.
package client

import (
	"context"

	api "github.com/podhmo/go-classic-mpa-sample/internal/apiwire"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
)

func (c *Client) ListWorkspaces(ctx context.Context) ([]*legacycontract.Workspace, error) {
	var res struct {
		Workspaces []api.Workspace `json:"workspaces"`
	}
	if err := c.do(ctx, "GET", "/workspaces", nil, &res); err != nil {
		return nil, err
	}
	out := []*legacycontract.Workspace{}
	for _, w := range res.Workspaces {
		out = append(out, workspaceFromDTO(w))
	}
	return out, nil
}

func (c *Client) WorkspaceBySlug(ctx context.Context, slug string) (*legacycontract.Workspace, error) {
	var res struct {
		Workspace api.Workspace `json:"workspace"`
	}
	if err := c.doRecordEndpoint(ctx, "GET", "/workspaces/"+slug, nil, &res); err != nil {
		return nil, err
	}
	return workspaceFromDTO(res.Workspace), nil
}

func (c *Client) CreateWorkspace(ctx context.Context, in legacycontract.WorkspaceInput) (int64, error) {
	var res struct {
		Workspace api.Workspace `json:"workspace"`
	}
	err := c.do(ctx, "POST", "/workspaces", map[string]any{
		"slug":        in.Slug,
		"name":        in.Name,
		"description": in.Description,
	}, &res)
	if err != nil {
		return 0, err
	}
	return res.Workspace.ID, nil
}

func (c *Client) DeleteWorkspace(ctx context.Context, slug string) error {
	return c.doRecordEndpoint(ctx, "DELETE", "/workspaces/"+slug, nil, nil)
}

func workspaceFromDTO(w api.Workspace) *legacycontract.Workspace {
	return &legacycontract.Workspace{
		ID:              w.ID,
		Slug:            w.Slug,
		Name:            w.Name,
		Description:     w.Description,
		IssueCount:      w.IssueCount,
		DiscussionCount: w.DiscussionCount,
		CreatedAt:       parseTime(w.CreatedAt),
	}
}
