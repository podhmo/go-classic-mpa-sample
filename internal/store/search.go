package store

import "github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"

type IssueSearchQuery = legacycontract.IssueSearchQuery

func ParseIssueSearchQuery(q string) IssueSearchQuery {
	return legacycontract.ParseIssueSearchQuery(q)
}
