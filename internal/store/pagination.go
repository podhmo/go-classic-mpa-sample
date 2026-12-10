package store

import "github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"

const (
	DefaultListPerPage = legacycontract.DefaultListPerPage
	MaxListPage        = legacycontract.MaxListPage
	MaxListPerPage     = legacycontract.MaxListPerPage
)

// normalizePage applies the list endpoint defaults and rejects absurd page
// numbers back to page 1. Store methods normalize even when callers forgot
// to validate input themselves.
func normalizePage(page, perPage int) (int, int) {
	if page < 1 || page > MaxListPage {
		page = 1
	}
	if perPage <= 0 {
		perPage = DefaultListPerPage
	} else if perPage > MaxListPerPage {
		perPage = MaxListPerPage
	}
	return page, perPage
}
