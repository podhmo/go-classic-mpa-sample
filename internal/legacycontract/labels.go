package legacycontract

import (
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"
)

const (
	KindLabelIssue      = "issue"
	KindLabelDiscussion = "discussion"
)

// ErrDuplicateLabel reports a create/update that would produce a second
// label with the same kind, name and scope.
var ErrDuplicateLabel = errors.New("store: label already exists")

// Label is a named, colored tag that can be attached to issues or
// discussions, depending on Kind. WorkspaceID is 0 for shared master
// labels. Archived labels keep their attachments but are hidden from
// pickers and filters.
type Label struct {
	ID          int64
	WorkspaceID int64 // 0 means master data shared by all workspaces
	Kind        string
	Name        string
	Color       string // CSS hex color, e.g. "#d73a4a"
	Version     int64
	Archived    bool
}

// LabelInput carries validated form values for create/update. Kind and
// scope are fixed at creation and not part of the input.
type LabelInput struct {
	Name  string
	Color string
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the update conditional on the row still carrying that version.
	ExpectedVersion int64
}

// MaxLabelNameRunes is the label name length limit.
const MaxLabelNameRunes = 64

// labelColorRE is the color rule for labels — they render through the
// --label-color CSS custom property, so only a 6-digit hex color is
// accepted.
var labelColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ValidateLabelInput validates a LabelInput value.
func ValidateLabelInput(in LabelInput) FieldErrors {
	var errs FieldErrors
	switch {
	case in.Name == "":
		errs = FieldErrors{"name": required("Name is required.")}
	case utf8.RuneCountInString(in.Name) > MaxLabelNameRunes:
		errs = FieldErrors{"name": tooLong(fmt.Sprintf("Name must be %d characters or fewer.", MaxLabelNameRunes), MaxLabelNameRunes)}
	}
	if !labelColorRE.MatchString(in.Color) {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["color"] = FieldError{Code: ErrCodeHexColor, Message: "Color must be a hex color like #d73a4a."}
	}
	return errs
}
