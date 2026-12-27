package store

const (
	// DefaultListPerPage is the HTML list page size.
	DefaultListPerPage = 20
	// MaxListPage bounds accepted page numbers so huge query values cannot
	// overflow pagination arithmetic.
	MaxListPage = 1_000_000
	// MaxListPerPage bounds accepted page sizes for the same reason.
	MaxListPerPage = 1_000_000
)

// normalizePage applies the list endpoint defaults and rejects absurd page
// numbers back to page 1. Store methods normalize even when callers forgot
// to validate input themselves.
//
//declscope:shared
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
