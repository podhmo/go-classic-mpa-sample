package actions

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/model"

	passwordauth "github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// CreateUser registers a user with a pre-computed bcrypt password hash.
func CreateUser(ctx context.Context, name, passwordHash string) (*models.User, error) {
	user := &models.User{Name: name, Password: &passwordHash}
	if err := model.Create(ctx, user); err != nil {
		if db.IsUniqueViolation(err) {
			return nil, store.ErrDuplicateName
		}
		return nil, err
	}
	return user, nil
}

// AuthenticateUser verifies a login password, migrating a legacy Argon2id
// hash to bcrypt after successful verification. Argon2id passwords longer
// than bcrypt's 72-byte input limit remain legacy until a future password
// change or reset flow replaces them.
func AuthenticateUser(ctx context.Context, name, password string) (*models.User, error) {
	user, err := model.Query[models.User]().Where("name", "=", name).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}

	if user.Password != nil && passwordauth.VerifyBcryptPassword(password, *user.Password) {
		return &user, nil
	}
	if user.LegacyPassword == nil || !passwordauth.VerifyPassword(password, *user.LegacyPassword) {
		return nil, store.ErrInvalidCredentials
	}
	if len(password) > laravelhash.MaxBytes {
		return &user, nil
	}

	migrated, err := passwordauth.HashBcryptPassword(password)
	if err != nil {
		return nil, err
	}
	if err := model.Update(ctx, &user, db.Values{"password": migrated, "password_hash": nil}); err != nil {
		return nil, err
	}
	return &user, nil
}
