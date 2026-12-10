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
	"go.laravel.com/urls"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
)

// List reads every workspace with its issue/discussion counts.
func List(ctx context.Context) ([]*models.Workspace, error) {
	workspaces, err := model.Query[models.Workspace]().WithCount("issues", "discussions").OrderBy("slug").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*models.Workspace, 0, len(workspaces))
	for i := range workspaces {
		out = append(out, &workspaces[i])
	}
	return out, nil
}

func find(ctx context.Context, column string, value any, counts bool) (*models.Workspace, error) {
	query := model.Query[models.Workspace]().WhereEq(column, value).
		When(counts, func(q *model.Builder[models.Workspace]) *model.Builder[models.Workspace] {
			return q.WithCount("issues", "discussions")
		})
	ws, err := query.First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

func fromRoute(r *lweb.Request, counts bool) (*models.Workspace, error) {
	query := model.Query[models.Workspace]().
		When(counts, func(q *model.Builder[models.Workspace]) *model.Builder[models.Workspace] {
			return q.WithCount("issues", "discussions")
		})
	ws, err := query.FromRoute(r, "workspace")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

// FromRoute resolves the `{workspace}` slug with content counts populated.
func FromRoute(r *lweb.Request) (*models.Workspace, error) {
	return fromRoute(r, true)
}

// RefFromRoute resolves the `{workspace}` slug without content counts for hot
// scoped endpoints that only need identity/slug fields.
func RefFromRoute(r *lweb.Request) (*models.Workspace, error) {
	return fromRoute(r, false)
}

// BySlug reads one workspace with counts populated.
func BySlug(ctx context.Context, slug string) (*models.Workspace, error) {
	return find(ctx, "slug", slug, true)
}

// ByID reads one workspace with counts populated.
func ByID(ctx context.Context, id int64) (*models.Workspace, error) {
	return find(ctx, "id", id, true)
}

// RefBySlug reads one workspace without content counts for hot scoped routes.
func RefBySlug(ctx context.Context, slug string) (*models.Workspace, error) {
	return find(ctx, "slug", slug, false)
}

func LookupDefault(ctx context.Context) (*models.Workspace, error) {
	ws, err := RefBySlug(ctx, models.DefaultWorkspaceSlug)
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

// RebasePath regenerates the current named route in another workspace while
// preserving the request's raw query string byte-for-byte.
func RebasePath(r *lweb.Request, workspaceSlug string) string {
	params := urls.Params{}
	for _, name := range routeParamNames(r.Route().URI) {
		value := r.PathValue(name)
		if name == "workspace" {
			value = workspaceSlug
		}
		params[name] = value
	}
	target := routepath.MustPath(r, r.Route().Name, params)
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return target
}

func routeParamNames(pattern string) []string {
	var names []string
	for {
		start := strings.IndexByte(pattern, '{')
		if start < 0 {
			return names
		}
		end := strings.IndexByte(pattern[start:], '}')
		if end < 0 {
			return names
		}
		raw := pattern[start+1 : start+end]
		name := strings.SplitN(raw, ":", 2)[0]
		name = strings.TrimSuffix(name, "?")
		if name != "" {
			names = append(names, name)
		}
		pattern = pattern[start+end+1:]
	}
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
