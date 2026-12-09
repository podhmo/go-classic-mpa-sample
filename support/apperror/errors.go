package apperror

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"

	laravelauth "go.laravel.com/auth"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
)

// localizedError carries the legacy error-page message keys through
// Laravel's error chain. The renderer resolves them after locale middleware
// has run, so handlers do not need to know the current language only to fail.
type localizedError struct {
	status     int
	headingKey string
	messageKey string
	cause      error
}

func (e *localizedError) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.messageKey
}

func (e *localizedError) Unwrap() error { return e.cause }

func (e *localizedError) StatusCode() int { return e.status }

func Failure(status int, headingKey, messageKey string, cause error) *lweb.Response {
	return lweb.Fail(&localizedError{
		status:     status,
		headingKey: headingKey,
		messageKey: messageKey,
		cause:      cause,
	})
}

type errorPage struct {
	layout.Base
	Code    int
	Heading string
	Message string
}

type userStore interface {
	layout.UserStore
	UserByID(context.Context, int64) (*store.User, error)
}

func Render(st userStore) func(*lweb.Request, error) *lweb.Response {
	return func(r *lweb.Request, err error) *lweb.Response {
		if r.ExpectsJSON() {
			return nil
		}
		var invalid *lweb.InputError
		if errors.As(err, &invalid) {
			return nil
		}

		status := lweb.StatusOf(err)
		lang := legacyweb.ResolveLocale(r.Request).Lang
		headingKey, messageKey := errorKeys(r, status)
		var localized *localizedError
		if errors.As(err, &localized) {
			headingKey = localized.headingKey
			messageKey = localized.messageKey
		}

		heading := http.StatusText(status)
		if headingKey != "" {
			heading = legacyweb.MessageText(lang, headingKey)
		}
		message := lweb.PublicMessage(r, err)
		if messageKey != "" {
			message = legacyweb.MessageText(lang, messageKey)
		}
		if status >= 500 {
			// PublicMessage is intentionally English and generic. The legacy app
			// always used the localized stable 500 copy instead.
			message = legacyweb.MessageText(lang, "ErrInternalM")
		}

		var user *store.User
		if idText := laravelauth.ID(r); idText != "" {
			if id, parseErr := strconv.ParseInt(idText, 10, 64); parseErr == nil {
				if resolved, resolveErr := st.UserByID(r, id); resolveErr == nil {
					user = resolved
				}
			}
		}
		if user == nil {
			if resolved, resolveErr := legacyweb.ResolveSessionUser(r, st, r.Request); resolveErr == nil {
				user = resolved
			}
		}

		res := lweb.View("errors.error", errorPage{
			Base:    layout.Base{User: user},
			Code:    status,
			Heading: heading,
			Message: message,
		}).WithStatus(status)
		var withHeaders *lweb.Error
		if errors.As(err, &withHeaders) {
			maps.Copy(res.Header, withHeaders.Header)
		}
		return res
	}
}

func errorKeys(r *lweb.Request, status int) (headingKey, messageKey string) {
	switch status {
	case http.StatusNotFound:
		return "ErrNotFoundH", "ErrNotFoundM"
	case http.StatusBadRequest:
		return "ErrBadRequestH", badRequestMessageKey(r)
	case http.StatusConflict:
		return conflictErrorKeys(r)
	case http.StatusUnprocessableEntity:
		return unprocessableErrorKeys(r)
	case http.StatusRequestEntityTooLarge:
		return "ErrFormTooLargeH", "ErrFormTooLargeM"
	default:
		if status >= 500 {
			return "ErrInternalH", "ErrInternalM"
		}
		return "", ""
	}
}

func badRequestMessageKey(r *lweb.Request) string {
	path := r.URL.Path
	switch {
	case strings.Contains(path, "/hide") || strings.Contains(path, "/unhide"):
		return "ErrHideReason"
	case strings.HasSuffix(path, "/answer"):
		return "ErrAnswerValue"
	case strings.HasSuffix(path, "/archive"):
		return "ErrArchivedValue"
	case strings.HasSuffix(path, "/status"):
		if strings.HasPrefix(path, "/pulls/") {
			return "ErrUnknownStatus"
		}
		return "ErrStatusValue"
	case strings.HasSuffix(path, "/merge"):
		return "ErrUnknownMethod"
	case strings.HasPrefix(path, "/pulls/") && strings.Contains(path, "/comments"):
		return "ErrAnchorInvalid"
	case strings.Contains(path, "/fragments/"):
		return "ErrInvalidIDs"
	default:
		return ""
	}
}

func conflictErrorKeys(r *lweb.Request) (string, string) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/pulls/") {
		switch {
		case strings.HasSuffix(path, "/merge"), strings.HasSuffix(path, "/repair-pin"):
			return "ErrNotMergeableH", "ErrMergeOnlyM"
		default:
			return "ErrPRTransitionH", "ErrPRTransitionM"
		}
	}
	return "ErrVersionConflictH", "ErrVersionConflictM"
}

func unprocessableErrorKeys(r *lweb.Request) (string, string) {
	path := r.URL.Path
	switch {
	case strings.HasSuffix(path, "/answer"):
		return "ErrAnswerQAH", "ErrAnswerQAM"
	case isWorkspaceDeletePath(path):
		return "ErrDeleteLastWsH", "ErrDeleteLastWsM"
	case strings.HasPrefix(path, "/pulls/"):
		return "ErrUnprocessableH", "ErrAnchorPath"
	default:
		return "ErrUnprocessableH", ""
	}
}

func isWorkspaceDeletePath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 3 && parts[0] == "w" && parts[2] == "delete"
}
