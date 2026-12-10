package actions

import (
	"context"

	laravelauth "go.laravel.com/auth"
	"go.laravel.com/db"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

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
func AuthenticateUser(r *lweb.Request, name, password string) (*models.User, error) {
	user, err := laravelauth.Validate[models.User](r, name, password)
	if err != nil {
		return nil, err
	}
	if user != nil {
		return user, nil
	}

	legacy, err := model.Query[models.User]().Scope(models.UserNamed(name)).First(r)
	if db.IsNotFound(err) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if legacy.LegacyPassword == nil || !passwordauth.VerifyPassword(password, *legacy.LegacyPassword) {
		return nil, ErrInvalidCredentials
	}
	if len(password) > laravelhash.MaxBytes {
		return &legacy, nil
	}

	migrated, err := laravelhash.Make(r, password)
	if err != nil {
		return nil, err
	}
	if err := model.Update(r, &legacy, db.Values{"password": migrated, "password_hash": nil}); err != nil {
		return nil, err
	}
	return &legacy, nil
}
