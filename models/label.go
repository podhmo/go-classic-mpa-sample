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

// LabelActive keeps rows that can be newly linked or referenced by name.
// Management screens sometimes need archived rows too, so their dynamic
// archived filter stays outside this scope.
func LabelActive(q *model.Builder[Label]) *model.Builder[Label] {
	return q.WhereEq("archived", false)
}

// LabelOfKind keeps rows owned by one resource kind. Kind is part of label
// identity, but archived and workspace visibility vary by caller and stay as
// separate scopes or dynamic filters.
func LabelOfKind(kind string) func(*model.Builder[Label]) *model.Builder[Label] {
	return func(q *model.Builder[Label]) *model.Builder[Label] {
		return q.WhereEq("kind", kind)
	}
}

// LabelVisibleInWorkspace keeps shared master rows plus rows owned by one
// workspace. Kind and archived visibility stay separate because callers use
// different combinations of them.
func LabelVisibleInWorkspace(wsID int64) func(*model.Builder[Label]) *model.Builder[Label] {
	return func(q *model.Builder[Label]) *model.Builder[Label] {
		return q.WhereNull("workspace_id").OrWhereBelongsTo("workspace", &Workspace{ID: wsID})
	}
}
