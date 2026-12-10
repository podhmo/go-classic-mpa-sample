// Package legacybcrypt holds the frozen classic bcrypt compatibility
// primitives. Production authentication uses go.laravel.com/hash directly;
// this package exists for the internal/store and internal/web comparison
// implementation that still performs its own Argon2id-to-bcrypt migration.
package legacybcrypt

import (
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// HashPassword returns a bcrypt hash in Laravel's $2y$ form. Go's bcrypt
// implementation writes $2a$; the hash body is compatible.
func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	return "$2y$" + strings.TrimPrefix(string(hashed), "$2a$"), nil
}

// VerifyPassword reports whether password matches a $2y$/$2a$ bcrypt hash.
func VerifyPassword(password, encoded string) bool {
	if strings.HasPrefix(encoded, "$2y$") {
		encoded = "$2a$" + encoded[4:]
	}
	return bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password)) == nil
}
