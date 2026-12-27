package gitrepo

import "strings"

// validateRevArg rejects refs that are empty or could be read as an option
// by a git subcommand. Everything else is proven by the git call itself.
//
//declscope:shared
func validateRevArg(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return ErrBadRef
	}
	return nil
}

// ValidatePath enforces the review-comment path rule: a plain
// repo-relative path that cannot be read as a flag or pathspec magic
// (docs/sketch/ja/pull-requests.md §9). Callers additionally check the
// path against the changed-files set.
func ValidatePath(p string) error {
	switch {
	case p == "":
		return errBadPath
	case strings.HasPrefix(p, "/"), strings.HasPrefix(p, "-"), strings.HasPrefix(p, ":"):
		return errBadPath
	case strings.HasPrefix(p, "./"), strings.Contains(p, ".."), strings.Contains(p, "::"):
		return errBadPath
	}
	return nil
}

// isHexObjectID reports whether s looks like a hex object id.
//
//declscope:shared
func isHexObjectID(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// isCommitSHA reports whether s is a full object id, the only form whose
// log/merge result is safe to cache: branch names can move, object ids cannot.
//
//declscope:shared
func isCommitSHA(s string) bool {
	return (len(s) == 40 || len(s) == 64) && isHexObjectID(s)
}
