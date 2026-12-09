// Package inputlimits owns the shared production browser input bounds.
package inputlimits

const (
	// MaxTitleRunes is the title/name length limit for issues, discussions,
	// pulls, and workspaces.
	MaxTitleRunes = 200
	// MaxBodyRunes is the length limit for bodies and comments.
	MaxBodyRunes = 10000
	// MaxLabelNameRunes is the label name length limit.
	MaxLabelNameRunes = 64
	// MaxFormBytes caps POST request bodies (forms only send a few fields).
	MaxFormBytes = 1 << 20 // 1 MiB
)
