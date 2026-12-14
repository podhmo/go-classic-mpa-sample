package avatar

import "testing"

func TestChoosePrefersLeastUsedKeys(t *testing.T) {
	t.Parallel()

	counts := map[string]int{}
	seen := map[string]bool{}
	for range len(catalog) {
		key := Choose(counts)
		if seen[key] {
			t.Fatalf("Choose repeated %q before the catalog was exhausted", key)
		}
		seen[key] = true
		counts[key]++
	}
	if len(seen) != len(catalog) {
		t.Fatalf("Choose used %d keys, want %d", len(seen), len(catalog))
	}
}

func TestChooseStaysOnMinimumAfterCatalogIsUsed(t *testing.T) {
	t.Parallel()

	counts := map[string]int{}
	for _, e := range catalog {
		counts[e.key] = 2
	}
	counts[catalog[0].key] = 1
	for range 20 {
		if got := Choose(counts); got != catalog[0].key {
			t.Fatalf("Choose() = %q, want sole least-used key %q", got, catalog[0].key)
		}
	}
}

func TestLookupRejectsUnknownKeys(t *testing.T) {
	t.Parallel()

	if _, ok := Lookup(catalog[0].key); !ok {
		t.Fatalf("Lookup(%q) missing known key", catalog[0].key)
	}
	for _, key := range []string{"", "unknown", catalog[0].key + "-copy"} {
		if _, ok := Lookup(key); ok {
			t.Errorf("Lookup(%q) succeeded for an invalid key", key)
		}
	}
}
