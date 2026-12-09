// Package workspace holds workspace lookup and canonical redirect semantics
// shared by the Laravel browser resources.
package workspace

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Legacy converts a workspace model to the legacy view DTO while layout and
// compatibility code keep that shape.
func Legacy(ws *models.Workspace) *store.Workspace {
	return &store.Workspace{
		ID:              ws.ID,
		Slug:            ws.Slug,
		Name:            ws.Name,
		Description:     ws.Description,
		CreatedAt:       ws.CreatedAt,
		IssueCount:      ws.IssuesCount,
		DiscussionCount: ws.DiscussionsCount,
	}
}

// List reads every workspace with its issue/discussion counts.
func List(ctx context.Context) ([]*store.Workspace, error) {
	workspaces, err := model.Query[models.Workspace]().WithCount("issues", "discussions").OrderBy("slug").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*store.Workspace, 0, len(workspaces))
	for i := range workspaces {
		out = append(out, Legacy(&workspaces[i]))
	}
	return out, nil
}

func find(ctx context.Context, column string, value any, counts bool) (*store.Workspace, error) {
	query := model.Query[models.Workspace]().Where(column, "=", value)
	if counts {
		query = query.WithCount("issues", "discussions")
	}
	ws, err := query.First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return Legacy(&ws), nil
}

// BySlug reads one workspace with counts populated.
func BySlug(ctx context.Context, slug string) (*store.Workspace, error) {
	return find(ctx, "slug", slug, true)
}

// ByID reads one workspace with counts populated.
func ByID(ctx context.Context, id int64) (*store.Workspace, error) {
	return find(ctx, "id", id, true)
}

// RefBySlug reads one workspace without content counts for hot scoped routes.
func RefBySlug(ctx context.Context, slug string) (*store.Workspace, error) {
	return find(ctx, "slug", slug, false)
}

func LookupDefault(ctx context.Context) (*store.Workspace, error) {
	ws, err := RefBySlug(ctx, store.DefaultWorkspaceSlug)
	if err == nil {
		return ws, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	list, err := List(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0], nil
}

func RebasePath(r *lweb.Request, prefix string) string {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	target := prefix
	if len(parts) > 2 {
		target += "/" + parts[2]
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return target
}

type CanonicalRedirect struct {
	Target string
}

func (e *CanonicalRedirect) Error() string {
	return "canonical workspace redirect"
}

func Error(err error) *lweb.Response {
	var redirect *CanonicalRedirect
	if errors.As(err, &redirect) {
		return lweb.Redirect(redirect.Target).WithStatus(http.StatusFound)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return lweb.Abort(http.StatusNotFound)
	}

	return lweb.Fail(err)
}
