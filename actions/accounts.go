package actions

import (
	"context"

	"go.laravel.com/db"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
	passwordauth "github.com/podhmo/go-classic-mpa-sample/support/passwordauth"
)

// CreateUser registers a user with a pre-computed bcrypt password hash.
func CreateUser(ctx context.Context, name, passwordHash string) (*models.User, error) {
	user := &models.User{Name: name, Password: &passwordHash}
	if err := model.Create(ctx, user); err != nil {
		if db.IsUniqueViolation(err) {
			return nil, ErrDuplicateName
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
	if db.IsNotFound(err) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}

	if user.Password != nil && laravelhash.Check(password, *user.Password) {
		if laravelhash.NeedsRehash(ctx, *user.Password) {
			rehashed, err := laravelhash.Make(ctx, password)
			if err != nil {
				return nil, err
			}
			if err := model.Update(ctx, &user, db.Values{"password": rehashed}); err != nil {
				return nil, err
			}
		}
		return &user, nil
	}
	if user.LegacyPassword == nil || !passwordauth.VerifyPassword(password, *user.LegacyPassword) {
		return nil, ErrInvalidCredentials
	}
	if len(password) > laravelhash.MaxBytes {
		return &user, nil
	}

	migrated, err := laravelhash.Make(ctx, password)
	if err != nil {
		return nil, err
	}
	if err := model.Update(ctx, &user, db.Values{"password": migrated, "password_hash": nil}); err != nil {
		return nil, err
	}
	return &user, nil
}
