package issueload

import (
	"reflect"
	"testing"
)

func TestParseSearchQuery(t *testing.T) {
	got := ParseSearchQuery(`is:open label:Bug author:demo label:"Bug Fix" crash can't unknown:term`)
	want := SearchQuery{
		Terms:    []string{"crash", "can't", "unknown:term"},
		Statuses: []string{"open"},
		Labels:   []string{"Bug", "Bug Fix"},
		Authors:  []string{"demo"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseSearchQuery() = %#v, want %#v", got, want)
	}
}
