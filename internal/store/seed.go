package store

import (
	"context"

	"github.com/podhmo/go-classic-mpa-sample/database/demoseed"
)

// SeedMasterData ensures the reference data a usable classic comparison
// database needs. Production master data ownership is database/seeders; this
// method remains the classic store compatibility wrapper.
func (s *Store) SeedMasterData(ctx context.Context) error {
	if err := s.EnsureDefaultWorkspace(ctx); err != nil {
		return err
	}
	return s.SeedCategories(ctx)
}

// SeedCategories inserts the fixed discussion categories when the table is
// empty.
func (s *Store) SeedCategories(ctx context.Context) error {
	return demoseed.SeedCategories(ctx, s.db)
}

// SeedDemoData inserts the opt-in demo corpus. Production calls
// seeders.EnsureDemoData directly; this method remains for classic store
// tests and comparison-corpus consumers.
func (s *Store) SeedDemoData(ctx context.Context) error {
	return demoseed.Seed(ctx, s.db)
}
