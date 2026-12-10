package partial

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
)

// Wants reports the HTML-fragment form submission contract shared
// with the legacy client. It is deliberately separate from Accept/JSON
// content negotiation: X-Partial means progressive enhancement of a normal
// browser form POST.
func Wants(r *lweb.Request) bool {
	return r.Header.Get("X-Partial") == "1"
}

func ValidationInputError(err error) *lweb.InputError {
	var inputErr *lweb.InputError
	if errors.As(err, &inputErr) {
		return inputErr
	}
	return nil
}

func InputError(field, message string) *lweb.InputError {
	return &lweb.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// InvalidForm renders a validation failure as the form fragment the
// delegated partial-submit client swaps in. Redirect-back validation flashes
// input as part of the framework error path, but an immediate fragment render
// crosses no redirect boundary, so the handler stores only the fields the
// form is allowed to repopulate for this response. Session.Now keeps that
// input out of the next full-page GET.
func InvalidForm(r *lweb.Request, invalid *lweb.InputError, oldInput map[string]any, render func() *lweb.Response) *lweb.Response {
	if invalid == nil || !Wants(r) {
		return nil
	}
	r.Session().Now("_old_input", oldInput)
	return render().
		WithErrors(invalid).
		WithStatus(http.StatusUnprocessableEntity)
}

// MissingVersionConflict rejects edit posts that do not carry a positive
// optimistic-concurrency token. Falling back to an unconditional update would
// let a crafted or damaged form overwrite concurrent edits; replaying the
// submitted positive token is handled by the validation-error rendering.
func MissingVersionConflict(version int64) *lweb.Response {
	if version > 0 {
		return nil
	}
	return apperror.Failure(http.StatusConflict, "ErrVersionConflictH", "ErrVersionConflictM", nil)
}
