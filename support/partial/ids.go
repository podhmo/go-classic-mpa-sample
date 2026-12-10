package partial

import (
	"fmt"
	"strconv"
	"strings"

	lweb "go.laravel.com/web"
)

// IDSet parses a repeated/comma-separated fragment id query parameter. A
// missing key returns nil so callers can distinguish "unfiltered" from an
// explicitly empty selection; malformed or non-positive ids are rejected.
func IDSet(r *lweb.Request, key string) (map[int64]bool, error) {
	raw, present := r.URL.Query()[key]
	if !present {
		return nil, nil
	}
	ids := map[int64]bool{}
	for _, part := range strings.Split(strings.Join(raw, ","), ",") {
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			return nil, fmt.Errorf("invalid fragment id %q", part)
		}
		ids[id] = true
	}
	return ids, nil
}
