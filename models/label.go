package models

const (
	LabelKindIssue      = "issue"
	LabelKindDiscussion = "discussion"
)

// Label is managed issue/discussion metadata. WorkspaceID is nil for the
// shared master rows; legacy store projections translate that nil to 0.
type Label struct {
	ID          int64  `json:"id"`
	WorkspaceID *int64 `json:"workspace_id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Version     int64  `json:"version" db:",default"`
	Archived    bool   `json:"archived"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}
