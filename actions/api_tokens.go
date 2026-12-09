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
	stored := &models.APIToken{ID: passwordauth.HashToken(token), UserID: userID}
	if err := model.Create(ctx, stored); err != nil {
		return "", err
	}
	return token, nil
}

// APITokenUser resolves a plaintext token to its owning user.
func APITokenUser(ctx context.Context, token string) (*models.User, error) {
	stored, err := model.Query[models.APIToken]().
		With("user").
		Find(ctx, passwordauth.HashToken(token))
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if stored.User == nil {
		return nil, sql.ErrNoRows
	}
	return stored.User, nil
}

// DeleteAPIToken revokes by plaintext value; missing tokens are a no-op.
func DeleteAPIToken(ctx context.Context, token string) error {
	_, err := model.Query[models.APIToken]().Where("id", "=", passwordauth.HashToken(token)).Delete(ctx)
	return err
}

// APIToken is token metadata for administration. Plaintext is never stored.
type APIToken struct {
	ID        string
	CreatedAt time.Time
	User      *models.User
}

// ListAPITokens returns token metadata newest first. Plaintext is never
// recoverable because ID is the stored hash.
func ListAPITokens(ctx context.Context) ([]*APIToken, error) {
	rows, err := model.Query[models.APIToken]().
		With("user").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*APIToken, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		if row.User == nil {
			continue
		}
		out = append(out, &APIToken{ID: row.ID, CreatedAt: row.CreatedAt, User: row.User})
	}
	return out, nil
}

// DeleteAPITokenByID revokes by the stored hash id shown in token listings.
func DeleteAPITokenByID(ctx context.Context, hash string) error {
	affected, err := model.Query[models.APIToken]().Where("id", "=", hash).Delete(ctx)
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
	count, err := model.Query[models.APIToken]().Count(ctx)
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
