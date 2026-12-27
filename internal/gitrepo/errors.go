//declscope:core

package gitrepo

import "errors"

// Sentinel errors surfaced to callers. Handlers map them to user-facing
// messages; the concrete *Error keeps stderr for the logs.
var (
	// ErrBadRef reports a ref argument that is empty, option-like, or does
	// not resolve to a commit in this repository.
	ErrBadRef = errors.New("gitrepo: bad or unknown ref")
	// errBadPath reports a repository-relative path that would be read as
	// a flag or pathspec magic by git (leading '-', '/', ':', or '..').
	//
	//declscope:shared
	errBadPath = errors.New("gitrepo: bad path")
	// errNotMergeable reports a merge that cannot happen by policy: the
	// base is not a local branch, or the range is already empty.
	//
	//declscope:shared
	errNotMergeable = errors.New("gitrepo: not mergeable")
	// errUnsupported reports an operation the detected git is too old
	// for (merge-tree --write-tree and the plumbing merge path need
	// git >= 2.38).
	//
	//declscope:shared
	errUnsupported = errors.New("gitrepo: operation needs git >= 2.38")
	// ErrConcurrentUpdate reports a lost compare-and-swap race on a ref:
	// another process moved it between our resolve and our update-ref.
	ErrConcurrentUpdate = errors.New("gitrepo: ref changed concurrently")
	// errUnrelated reports a base/head pair sharing no merge base
	// (unrelated histories) — like GitHub, such PRs cannot merge.
	errUnrelated = errors.New("gitrepo: unrelated histories")
)
