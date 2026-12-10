package models

import "go.laravel.com/model"

// activityOrder applies the user-selectable newest/oldest activity ordering.
// Empty and unknown values mean newest, matching the validated list filter
// contract. The id tie-breaker keeps pagination stable when timestamps match.
func activityOrder[T any](sort string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		if sort == "oldest" {
			return q.Oldest("created_at").Oldest("id")
		}
		return q.Latest("created_at").Latest("id")
	}
}

// IssueActivityOrder orders issue list rows by the validated activity sort.
func IssueActivityOrder(sort string) func(*model.Builder[Issue]) *model.Builder[Issue] {
	return activityOrder[Issue](sort)
}

// DiscussionActivityOrder orders discussion list rows by the validated activity sort.
func DiscussionActivityOrder(sort string) func(*model.Builder[Discussion]) *model.Builder[Discussion] {
	return activityOrder[Discussion](sort)
}

// PullRequestActivityOrder orders pull list rows by the validated activity sort.
func PullRequestActivityOrder(sort string) func(*model.Builder[PullRequest]) *model.Builder[PullRequest] {
	return activityOrder[PullRequest](sort)
}
