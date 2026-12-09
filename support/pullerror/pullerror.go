// Package pullerror maps pull persistence failures to the localized browser
// error pages shared by pull resource and sub-resource handlers.
package pullerror

import (
	"database/sql"
	"errors"
	"net/http"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
)

func Error(err error) *lweb.Response {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return lweb.Abort(http.StatusNotFound)
	case errors.Is(err, store.ErrVersionConflict):
		return apperror.Failure(http.StatusConflict, "ErrVersionConflictH", "ErrVersionConflictM", err)
	case errors.Is(err, store.ErrInvalidPRTransition):
		return apperror.Failure(http.StatusConflict, "ErrPRTransitionH", "ErrPRTransitionM", err)
	case errors.Is(err, store.ErrMergeInProgress):
		return apperror.Failure(http.StatusConflict, "ErrNotMergeableH", "ErrMergeInProgress", err)
	case errors.Is(err, store.ErrDuplicatePR):
		return apperror.Failure(http.StatusConflict, "ErrDupPRH", "ErrDupPRM", err)
	case errors.Is(err, store.ErrSameRef):
		return apperror.Failure(http.StatusUnprocessableEntity, "ErrSameRefH", "ErrSameRefM", err)
	default:
		return lweb.Fail(err)
	}
}
