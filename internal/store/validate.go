// Shared input validation: the field limits are domain rules enforced at
// every service boundary — the HTML forms and the JSON API (/api/v1) call
// the same functions so their validation cannot drift apart
// (docs/sketch/ja/cli-and-web-api.md, 検証 section).
package store

import (
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
)

const (
	MaxTitleRunes = legacycontract.MaxTitleRunes
	MaxBodyRunes  = legacycontract.MaxBodyRunes

	ErrCodeRequired    = legacycontract.ErrCodeRequired
	ErrCodeTooLong     = legacycontract.ErrCodeTooLong
	ErrCodeSlugPattern = legacycontract.ErrCodeSlugPattern
	ErrCodeHexColor    = legacycontract.ErrCodeHexColor
)

type FieldError = legacycontract.FieldError
type FieldErrors = legacycontract.FieldErrors

func required(msg string) FieldError { return FieldError{Code: ErrCodeRequired, Message: msg} }

func tooLong(msg string, limit int) FieldError {
	return FieldError{Code: ErrCodeTooLong, Limit: limit, Message: msg}
}

// ValidateIssueInput delegates to the frozen compatibility contract owner.
func ValidateIssueInput(in IssueInput) FieldErrors {
	return legacycontract.ValidateIssueInput(in)
}

// ValidateDiscussionInput validates a DiscussionInput value. A discussion
// must belong to exactly one category; the caller checks the category
// exists via the store.
func ValidateDiscussionInput(in DiscussionInput) FieldErrors {
	errs := ValidateIssueInput(IssueInput{Title: in.Title, Body: in.Body})
	if in.CategoryID == 0 {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["category"] = required("Category is required.")
	}
	return errs
}

// MaxLabelNameRunes is the label name length limit.
const MaxLabelNameRunes = legacycontract.MaxLabelNameRunes

// ValidateLabelInput delegates to the frozen compatibility contract owner.
func ValidateLabelInput(in LabelInput) FieldErrors {
	return legacycontract.ValidateLabelInput(in)
}

// WorkspaceSlugPattern exposes the slug regex text for error messages.
func WorkspaceSlugPattern() string { return legacycontract.WorkspaceSlugPattern() }

// ValidateWorkspaceInput delegates to the frozen compatibility contract owner.
func ValidateWorkspaceInput(in WorkspaceInput) FieldErrors {
	return legacycontract.ValidateWorkspaceInput(in)
}

// ValidateCommentBody delegates to the frozen compatibility contract owner.
func ValidateCommentBody(body string) FieldError {
	return legacycontract.ValidateCommentBody(body)
}

// ValidatePullRequestInput validates a PRInput value: title rules are the
// issue/discussion ones, and both refs are required (already normalized
// by the caller — sameness is a store error, not a field error).
func ValidatePullRequestInput(in PRInput) FieldErrors {
	errs := ValidateIssueInput(IssueInput{Title: in.Title, Body: in.Body})
	if in.BaseRef == "" {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["base"] = required("Base ref is required.")
	}
	if in.HeadRef == "" {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["head"] = required("Head ref is required.")
	}
	return errs
}
