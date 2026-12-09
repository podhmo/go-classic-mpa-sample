package legacycontract

import (
	"errors"
	"time"
)

// ErrDuplicateName reports a user name that is already taken (names are
// unique case-insensitively via COLLATE NOCASE).
var ErrDuplicateName = errors.New("store: user name already taken")

// ErrInvalidCredentials reports a failed login. The same error covers
// "no such user" and "wrong password" so callers cannot enumerate names.
var ErrInvalidCredentials = errors.New("store: invalid name or password")

// User is a registered account. Name is both the login name and the
// display name (splitting them is future work).
type User struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

// APIToken is the stored metadata of a per-user API token. The plaintext
// is never persisted — ID holds its SHA-256 hash (the primary key), so a
// listing can only show metadata, never the token itself.
type APIToken struct {
	ID        string // SHA-256 hex of the plaintext
	User      *User
	CreatedAt time.Time
}
