package actions

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	passwordauth "github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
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
func APITokenUser(ctx context.Context, token string) (*store.User, error) {
	userID, err := db.SelectOne[int64](ctx, "SELECT user_id FROM api_tokens WHERE id = ?", passwordauth.HashToken(token))
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}, nil
}

// DeleteAPIToken revokes by plaintext value; missing tokens are a no-op.
func DeleteAPIToken(ctx context.Context, token string) error {
	_, err := db.Exec(ctx, "DELETE FROM api_tokens WHERE id = ?", passwordauth.HashToken(token))
	return err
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
func ListAPITokens(ctx context.Context) ([]*store.APIToken, error) {
	rows, err := db.Select[apiTokenRow](ctx,
		`SELECT t.id, t.created_at, u.id AS user_id, u.name AS user_name, u.created_at AS user_created_at
		 FROM api_tokens t JOIN users u ON u.id = t.user_id
		 ORDER BY t.created_at DESC, t.id DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]*store.APIToken, 0, len(rows))
	for _, row := range rows {
		out = append(out, &store.APIToken{
			ID:        row.ID,
			CreatedAt: row.CreatedAt,
			User:      &store.User{ID: row.UserID, Name: row.UserName, CreatedAt: row.UserCreatedAt},
		})
	}
	return out, nil
}

// DeleteAPITokenByID revokes by the stored hash id shown in token listings.
func DeleteAPITokenByID(ctx context.Context, hash string) error {
	result, err := db.Exec(ctx, "DELETE FROM api_tokens WHERE id = ?", hash)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

// HasAPITokens reports whether any per-user API token exists.
func HasAPITokens(ctx context.Context) (bool, error) {
	count, err := db.Table("api_tokens").Count(ctx)
	return count > 0, err
}

// UserByName resolves one login name for local token administration.
func UserByName(ctx context.Context, name string) (*store.User, error) {
	user, err := model.Query[models.User]().Where("name", "=", name).First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}, nil
}
