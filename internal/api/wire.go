package api

import "github.com/podhmo/go-classic-mpa-sample/internal/apiwire"

// The wire shapes are aliases so existing server conversion code keeps its
// concise local names while ownership lives with the client-visible contract.
type Workspace = apiwire.Workspace
type Label = apiwire.Label
type User = apiwire.User
type Moderation = apiwire.Moderation
type Issue = apiwire.Issue
type Comment = apiwire.Comment
type DiscussionCategory = apiwire.DiscussionCategory
type Discussion = apiwire.Discussion
type DiscussionThread = apiwire.DiscussionThread
type DiscussionComment = apiwire.DiscussionComment
type PullRequest = apiwire.PullRequest
type PRComment = apiwire.PRComment
type PRCommit = apiwire.PRCommit
