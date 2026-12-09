package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
)

// Tokens adapts production API-token lookup to the frozen actor identity
// shape used by the /api/v1 compatibility boundary.
type Tokens struct {
	database *db.DB
}

func NewTokens(database *db.DB) *Tokens {
	return &Tokens{database: database}
}

func (s *Tokens) APITokenUser(ctx context.Context, token string) (*legacycontract.User, error) {
	user, err := actions.APITokenUser(s.database.Context(ctx), token)
	return legacyconv.User(user), err
}
