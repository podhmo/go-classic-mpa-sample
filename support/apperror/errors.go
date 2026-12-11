package apperror

import (
	"errors"
	"maps"
	"net/http"

	lmiddleware "go.laravel.com/middleware"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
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

func Render() func(*lweb.Request, error) *lweb.Response {
	return func(r *lweb.Request, err error) *lweb.Response {
		if r.ExpectsJSON() {
			return nil
		}
		if errors.Is(err, lmiddleware.ErrCSRFTokenMismatch) && r.Header.Get("X-Inertia") != "" {
			lang := uimessages.ResolveLocaleForRoute(r.Request, r.RouteIs("locale")).Lang
			return lweb.Back().
				WithStatus(http.StatusSeeOther).
				With("status", uimessages.MessageText(lang, "ErrPageExpired")).
				WithInput()
		}
		var invalid *lweb.InputError
		if errors.As(err, &invalid) {
			return nil
		}

		status := lweb.StatusOf(err)
		lang := uimessages.ResolveLocaleForRoute(r.Request, r.RouteIs("locale")).Lang
		headingKey, messageKey := errorKeys(r, status)
		var localized *localizedError
		if errors.As(err, &localized) {
			headingKey = localized.headingKey
			messageKey = localized.messageKey
		}

		heading := http.StatusText(status)
		if headingKey != "" {
			heading = uimessages.MessageText(lang, headingKey)
		}
		message := lweb.PublicMessage(r, err)
		if messageKey != "" {
			message = uimessages.MessageText(lang, messageKey)
		}
		if status >= 500 {
			// PublicMessage is intentionally English and generic. The legacy app
			// always used the localized stable 500 copy instead.
			message = uimessages.MessageText(lang, "ErrInternalM")
		}

		user := models.CurrentUser(r)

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
	switch {
	case r.RouteIs("*.hide", "*.unhide"):
		return "ErrHideReason"
	case r.RouteIs("discussions.comments.answer"):
		return "ErrAnswerValue"
	case r.RouteIs("labels.archive"):
		return "ErrArchivedValue"
	case r.RouteIs("pulls.status"):
		return "ErrUnknownStatus"
	case r.RouteIs("issues.status.update"):
		return "ErrStatusValue"
	case r.RouteIs("pulls.merge.store"):
		return "ErrUnknownMethod"
	case r.RouteIs("pulls.comments.*"):
		return "ErrAnchorInvalid"
	case r.RouteIs("*.fragments.*"):
		return "ErrInvalidIDs"
	default:
		return ""
	}
}

func conflictErrorKeys(r *lweb.Request) (string, string) {
	if r.RouteIs("pulls.*") {
		switch {
		case r.RouteIs("pulls.merge.store", "pulls.repair-pin"):
			return "ErrNotMergeableH", "ErrMergeOnlyM"
		default:
			return "ErrPRTransitionH", "ErrPRTransitionM"
		}
	}
	return "ErrVersionConflictH", "ErrVersionConflictM"
}

func unprocessableErrorKeys(r *lweb.Request) (string, string) {
	switch {
	case r.RouteIs("discussions.comments.answer"):
		return "ErrAnswerQAH", "ErrAnswerQAM"
	case r.RouteIs("workspaces.delete", "workspaces.destroy"):
		return "ErrDeleteLastWsH", "ErrDeleteLastWsM"
	case r.RouteIs("pulls.*"):
		return "ErrUnprocessableH", "ErrAnchorPath"
	default:
		return "ErrUnprocessableH", ""
	}
}
