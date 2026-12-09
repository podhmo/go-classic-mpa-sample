// Package pager builds the small page window shared by server-rendered lists.
package pager

import (
	"strconv"

	"go.laravel.com/pagination"
)

const (
	// DefaultListPerPage is the HTML list page size.
	DefaultListPerPage = 20
	// MaxListPage bounds accepted page numbers so huge query values cannot
	// overflow pagination arithmetic.
	MaxListPage = 1_000_000
	// MaxListPerPage bounds accepted page sizes for the same reason.
	MaxListPerPage = 1_000_000
)

type Pager struct {
	Page       int
	TotalPages int
	PrevURL    string
	NextURL    string
	URLs       []string
}

func New(page, totalPages int, pageURL func(int) string) Pager {
	p := Pager{Page: page, TotalPages: totalPages}
	if totalPages <= 1 {
		return p
	}
	if page > 1 {
		p.PrevURL = pageURL(page - 1)
	}
	if page < totalPages {
		p.NextURL = pageURL(page + 1)
	}
	start := page - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > totalPages {
		end = totalPages
	}
	start = end - 4
	if start < 1 {
		start = 1
	}
	for i := start; i <= end; i++ {
		p.URLs = append(p.URLs, pageURL(i))
	}
	return p
}

func ParsePage(raw string) int {
	page, err := strconv.Atoi(raw)
	if err == nil && page > 0 {
		return page
	}
	return 1
}

// ListPage normalizes browser list pagination into Laravel's pagination input
// while preserving the legacy fallback and overflow caps.
func ListPage(page, perPage int) pagination.Page {
	if page < 1 || page > MaxListPage {
		page = 1
	}
	if perPage <= 0 {
		perPage = DefaultListPerPage
	} else if perPage > MaxListPerPage {
		perPage = MaxListPerPage
	}
	return pagination.Page{Number: page, Size: perPage}
}
