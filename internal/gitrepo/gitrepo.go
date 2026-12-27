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
//
//declscope:core

package gitrepo

import (
	"fmt"
	"strings"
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

	pairCache pullPairCache
}

// HasMergeTree reports whether this git supports `merge-tree --write-tree`
// (git >= 2.38), gating both the conflict badge and the plumbing merge path.
func (r *Repo) HasMergeTree() bool { return r.Version.AtLeast(2, 38) }
