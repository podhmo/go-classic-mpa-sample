package legacycontract

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

const (
	// MaxTitleRunes is the title length limit for issues and discussions.
	MaxTitleRunes = 200
	// MaxBodyRunes is the length limit for bodies and comments.
	MaxBodyRunes = 10000
)

// FieldError is a single field's validation failure. Code is a stable
// machine key the web layer translates to the page locale; Limit carries
// the bound for "too_long" errors; Message is the default English text
// the JSON API returns as is.
type FieldError struct {
	Code    string
	Limit   int
	Message string
}

// Field error codes — the presentation layer maps them to localized
// messages (see internal/web's fieldErrText).
const (
	ErrCodeRequired    = "required"
	ErrCodeTooLong     = "too_long"
	ErrCodeSlugPattern = "pattern_slug"
	ErrCodeHexColor    = "hex_color"
)

// FieldErrors maps an input field name ("title", "body", "category") to a
// validation failure. nil means the input is valid.
type FieldErrors map[string]FieldError

// Any reports whether any field failed validation.
func (e FieldErrors) Any() bool { return len(e) > 0 }

func required(msg string) FieldError { return FieldError{Code: ErrCodeRequired, Message: msg} }

func tooLong(msg string, limit int) FieldError {
	return FieldError{Code: ErrCodeTooLong, Limit: limit, Message: msg}
}

// workspaceSlugRE is the identity rule for workspaces — the slug is the
// URL path segment and API key, so it stays lowercase ASCII.
var workspaceSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// WorkspaceSlugPattern exposes the slug regex text for error messages.
func WorkspaceSlugPattern() string { return workspaceSlugRE.String() }

// ValidateWorkspaceInput validates a WorkspaceInput value. Slug is
// required and must match the slug pattern; name defaults to the slug at
// insert time so it is optional here; description is plain text.
func ValidateWorkspaceInput(in WorkspaceInput) FieldErrors {
	var errs FieldErrors
	switch {
	case in.Slug == "":
		errs = FieldErrors{"slug": required("Slug is required.")}
	case !workspaceSlugRE.MatchString(in.Slug):
		errs = FieldErrors{"slug": FieldError{Code: ErrCodeSlugPattern, Message: "Slug must match " + workspaceSlugRE.String() + "."}}
	case utf8.RuneCountInString(in.Name) > MaxTitleRunes:
		errs = FieldErrors{"name": tooLong(fmt.Sprintf("Name must be %d characters or fewer.", MaxTitleRunes), MaxTitleRunes)}
	}
	if utf8.RuneCountInString(in.Description) > MaxBodyRunes {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["description"] = tooLong(fmt.Sprintf("Description must be %d characters or fewer.", MaxBodyRunes), MaxBodyRunes)
	}
	return errs
}
