package legacycontract

import (
	"fmt"
	"unicode/utf8"
)

// ValidateIssueInput validates an IssueInput value.
func ValidateIssueInput(in IssueInput) FieldErrors {
	var errs FieldErrors
	switch {
	case in.Title == "":
		errs = FieldErrors{"title": required("Title is required.")}
	case utf8.RuneCountInString(in.Title) > MaxTitleRunes:
		errs = FieldErrors{"title": tooLong(fmt.Sprintf("Title must be %d characters or fewer.", MaxTitleRunes), MaxTitleRunes)}
	}
	if utf8.RuneCountInString(in.Body) > MaxBodyRunes {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["body"] = tooLong(fmt.Sprintf("Body must be %d characters or fewer.", MaxBodyRunes), MaxBodyRunes)
	}
	return errs
}

// ValidateCommentBody validates a comment body; issue and discussion
// comments share the same rule. A zero FieldError means valid.
func ValidateCommentBody(body string) FieldError {
	switch {
	case body == "":
		return required("Body is required.")
	case utf8.RuneCountInString(body) > MaxBodyRunes:
		return tooLong(fmt.Sprintf("Comment must be %d characters or fewer.", MaxBodyRunes), MaxBodyRunes)
	}
	return FieldError{}
}
