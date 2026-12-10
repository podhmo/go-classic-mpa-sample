package models

import "go.laravel.com/model"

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

// LabelVisibleInWorkspace keeps shared master rows plus rows owned by one
// workspace. Kind and archived visibility stay separate because callers use
// different combinations of them.
func LabelVisibleInWorkspace(wsID int64) func(*model.Builder[Label]) *model.Builder[Label] {
	return func(q *model.Builder[Label]) *model.Builder[Label] {
		return q.WhereGroup(func(q *model.Builder[Label]) *model.Builder[Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		})
	}
}
