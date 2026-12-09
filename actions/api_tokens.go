package actions

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
	passwordauth "github.com/podhmo/go-classic-mpa-sample/support/passwordauth"
)

// CreateAPIToken issues an opaque API token and returns its plaintext once;
// only the SHA-256 id is stored.
func CreateAPIToken(ctx context.Context, userID int64) (string, error) {
	token, err := passwordauth.NewToken()
	if err != nil {
		return "", err
	}
	if err := db.Table("api_tokens").Insert(ctx, db.Values{
		"id":         passwordauth.HashToken(token),
		"user_id":    userID,
		"created_at": time.Now().UTC(),
	}); err != nil {
		return "", err
	}
	return token, nil
}

// APITokenUser resolves a plaintext token to its owning user.
func APITokenUser(ctx context.Context, token string) (*models.User, error) {
	userID, err := db.Table("api_tokens").Where("id", "=", passwordauth.HashToken(token)).Value[int64](ctx, "user_id")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// DeleteAPIToken revokes by plaintext value; missing tokens are a no-op.
func DeleteAPIToken(ctx context.Context, token string) error {
	_, err := db.Table("api_tokens").Where("id", "=", passwordauth.HashToken(token)).Delete(ctx)
	return err
}

// APIToken is token metadata for administration. Plaintext is never stored.
type APIToken struct {
	ID        string
	CreatedAt time.Time
	User      *models.User
}

type apiTokenRow struct {
	ID            string    `db:"id"`
	CreatedAt     time.Time `db:"created_at"`
	UserID        int64     `db:"user_id"`
	UserName      string    `db:"user_name"`
	UserCreatedAt time.Time `db:"user_created_at"`
}

// ListAPITokens returns token metadata newest first. Plaintext is never
// recoverable because ID is the stored hash.
func ListAPITokens(ctx context.Context) ([]*APIToken, error) {
	rows, err := db.Table("api_tokens as t").
		Select("t.id", "t.created_at", "u.id as user_id", "u.name as user_name", "u.created_at as user_created_at").
		Join("users as u", "u.id", "=", "t.user_id").
		OrderByDesc("t.created_at").
		OrderByDesc("t.id").
		Get[apiTokenRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*APIToken, 0, len(rows))
	for _, row := range rows {
		out = append(out, &APIToken{
			ID:        row.ID,
			CreatedAt: row.CreatedAt,
			User:      &models.User{ID: row.UserID, Name: row.UserName, CreatedAt: row.UserCreatedAt},
		})
	}
	return out, nil
}

// DeleteAPITokenByID revokes by the stored hash id shown in token listings.
func DeleteAPITokenByID(ctx context.Context, hash string) error {
	affected, err := db.Table("api_tokens").Where("id", "=", hash).Delete(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// HasAPITokens reports whether any per-user API token exists.
func HasAPITokens(ctx context.Context) (bool, error) {
	count, err := db.Table("api_tokens").Count(ctx)
	return count > 0, err
}

// UserByName resolves one login name for local token administration.
func UserByName(ctx context.Context, name string) (*models.User, error) {
	user, err := model.Query[models.User]().Where("name", "=", name).First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
