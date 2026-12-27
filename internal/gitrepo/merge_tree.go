package gitrepo

import "strings"

// parseMergeTreeNames reads the NUL-separated output of merge-tree
// --name-only -z: first field is the result tree's OID, the rest are
// conflicted paths (unquoted thanks to -z). ok=false means the output
// was not in that shape — a different failure wearing exit 1.
//
//declscope:shared
func parseMergeTreeNames(stdout string) (files []string, ok bool) {
	fields := strings.Split(stdout, "\x00")
	if len(fields) == 0 || !isHexObjectID(fields[0]) {
		return nil, false
	}
	for _, f := range fields[1:] {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, true
}
