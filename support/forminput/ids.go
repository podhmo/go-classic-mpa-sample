// Package forminput owns scalar conversions shared by browser form requests.
package forminput

import (
	"strconv"
	"strings"
)

// QuietPositiveID binds one positive integer ID while preserving the legacy
// checkbox-list contract: malformed, zero, and negative values are ignored
// instead of rejecting the whole form.
type QuietPositiveID int64

func (id *QuietPositiveID) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
	if err != nil || parsed <= 0 {
		*id = 0
		return nil
	}
	*id = QuietPositiveID(parsed)
	return nil
}

// PositiveIDs drops the zero placeholders produced by ignored input values.
func PositiveIDs(values []QuietPositiveID) []int64 {
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		if value > 0 {
			ids = append(ids, int64(value))
		}
	}
	return ids
}
