//declscope:shared

package web

import (
	"strconv"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// pagerData is the shared pagination nav model. URLs are prebuilt by each
// list handler because the query shape differs across resource types.
type pagerData struct {
	Page       int
	TotalPages int
	PrevURL    string
	NextURL    string
}

func newPager(page, totalPages int, pageURL func(int) string) pagerData {
	p := pagerData{Page: page, TotalPages: totalPages}
	if page > 1 {
		p.PrevURL = pageURL(page - 1)
	}
	if page < totalPages {
		p.NextURL = pageURL(page + 1)
	}
	return p
}

// parsePageQuery reads a positive page number. Absurd values fall back to
// page 1 so later (page-1)*perPage arithmetic cannot overflow.
func parsePageQuery(raw string) int {
	if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= store.MaxListPage {
		return n
	}
	return 1
}
