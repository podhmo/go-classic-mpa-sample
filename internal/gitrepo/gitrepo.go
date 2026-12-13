// Package gitrepo adapts a local git repository to the pull-requests
// feature: repository resolution, read-only queries (log, diff,
// merge-base, conflict probing) and merge execution. Everything shells
// out to the git binary — there is no in-process git library — so every
// operation runs as `git -C <toplevel> ...` with the inherited GIT_*
// environment scrubbed (an exported GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE
// would silently redirect -C's discovery). Refs and paths always travel
// as argv elements, never through a shell.
//
// Design: docs/sketch/ja/pull-requests.md.
package gitrepo

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors surfaced to callers. Handlers map them to user-facing
// messages; the concrete *Error keeps stderr for the logs.
var (
	// ErrBadRef reports a ref argument that is empty, option-like, or does
	// not resolve to a commit in this repository.
	ErrBadRef = errors.New("gitrepo: bad or unknown ref")
	// ErrBadPath reports a repository-relative path that would be read as
	// a flag or pathspec magic by git (leading '-', '/', ':', or '..').
	ErrBadPath = errors.New("gitrepo: bad path")
	// ErrNotMergeable reports a merge that cannot happen by policy: the
	// base is not a local branch, or the range is already empty.
	ErrNotMergeable = errors.New("gitrepo: not mergeable")
	// ErrUnsupported reports an operation the detected git is too old
	// for (merge-tree --write-tree and the plumbing merge path need
	// git >= 2.38).
	ErrUnsupported = errors.New("gitrepo: operation needs git >= 2.38")
	// ErrConcurrentUpdate reports a lost compare-and-swap race on a ref:
	// another process moved it between our resolve and our update-ref.
	ErrConcurrentUpdate = errors.New("gitrepo: ref changed concurrently")
	// ErrUnrelated reports a base/head pair sharing no merge base
	// (unrelated histories) — like GitHub, such PRs cannot merge.
	ErrUnrelated = errors.New("gitrepo: unrelated histories")
)

// DirtyWorktreeError reports an in-worktree merge target whose index or
// files carry uncommitted changes; merging there would entangle them, so
// the caller must commit/stash first.
type DirtyWorktreeError struct {
	Dir    string
	Status string // `git status --porcelain` output, for the message
}

func (e *DirtyWorktreeError) Error() string {
	return fmt.Sprintf("gitrepo: worktree %s has uncommitted changes", e.Dir)
}

// ConflictError reports a merge that merge-tree already proved
// conflicting — detected before any worktree/index is touched.
type ConflictError struct {
	Files []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("gitrepo: merge conflicts in %s", strings.Join(e.Files, ", "))
}

// Error wraps a failed git invocation, keeping argv and a stderr tail
// for diagnosis. ExitCode is the process exit status, or -1 when the
// command never reached exit (spawn failure, timeout kill).
type Error struct {
	Args     []string
	Stderr   string
	ExitCode int
	Err      error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), msg)
}

func (e *Error) Unwrap() error { return e.Err }

// Version is a parsed `git --version` triple.
type Version struct {
	Major, Minor, Patch int
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// AtLeast reports whether the version is >= major.minor.
func (v Version) AtLeast(major, minor int) bool {
	if v.Major != major {
		return v.Major > major
	}
	return v.Minor >= minor
}

// Repo is a resolved local repository: Dir is the toplevel of a (possibly
// linked) worktree, the only path the package runs git in.
type Repo struct {
	Dir     string
	Version Version
	// Shallow marks a clone with .git/shallow — merge-base lookups can
	// fail and the UI degrades to a "shallow repository" note.
	Shallow bool

	//declscope:shared
	pairCache pullPairCache
}

// HasMergeTree reports whether this git supports `merge-tree --write-tree`
// (git >= 2.38), gating both the conflict badge and the plumbing merge path.
func (r *Repo) HasMergeTree() bool { return r.Version.AtLeast(2, 38) }
