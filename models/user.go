package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// User is the account model shared by Laravel auth and the strangler-era
// store. Password is nullable during the Argon2id-to-bcrypt migration; a nil
// password simply cannot satisfy bcrypt verification.
type User struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Password       *string   `json:"-"`
	LegacyPassword *string   `db:"password_hash" json:"-"`
	RememberToken  *string   `json:"-"`
	CreatedAt      time.Time `json:"created_at"`

	APITokens []APIToken `json:"api_tokens,omitzero" model:"has_many"`
}

// UserNamed keeps rows owned by one exact login name. Password verification
// and author filtering compose additional semantics outside this identity
// scope.
func UserNamed(name string) func(*model.Builder[User]) *model.Builder[User] {
	return func(q *model.Builder[User]) *model.Builder[User] {
		return q.WhereEq("name", name)
	}
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	if u.Password == nil {
		return ""
	}
	return *u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

// CurrentUser returns the user authenticated by Laravel auth, or nil for a
// guest or a context without authentication middleware. Legacy session
// bridging installs the same user during migration.
func CurrentUser(ctx context.Context) *User {
	if auth.ID(ctx) == "" {
		return nil
	}
	return auth.User[User](ctx)
}
