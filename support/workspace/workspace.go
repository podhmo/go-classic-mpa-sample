// Package workspace holds workspace lookup and canonical redirect semantics
// shared by the Laravel browser resources.
package workspace

import (
	"context"
	"errors"
	"net/http"
	"strings"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

type LookupStore interface {
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
}

func LookupDefault(ctx context.Context, st LookupStore) (*store.Workspace, error) {
	ws, err := st.WorkspaceRefBySlug(ctx, store.DefaultWorkspaceSlug)
	if err == nil {
		return ws, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	list, err := st.ListWorkspaces(ctx)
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
	if errors.Is(err, store.ErrNotFound) {
		return lweb.Abort(http.StatusNotFound)
	}

	return lweb.Fail(err)
}
