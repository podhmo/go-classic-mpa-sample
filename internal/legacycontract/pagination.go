package legacycontract

const (
	// DefaultListPerPage is the HTML list page size.
	DefaultListPerPage = 20
	// MaxListPage bounds accepted page numbers so huge query values cannot
	// overflow pagination arithmetic.
	MaxListPage = 1_000_000
	// MaxListPerPage bounds accepted page sizes for the same reason.
	MaxListPerPage = 1_000_000
)
