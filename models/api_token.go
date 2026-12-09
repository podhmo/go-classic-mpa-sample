package models

import "time"

// APIToken is the stored metadata of an opaque machine token. ID is the
// token's SHA-256 hash; plaintext is never stored.
type APIToken struct {
	ID        string    `json:"id"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`

	User *User `json:"user,omitzero" model:"belongs_to,foreign_key=user_id"`
}

func (APIToken) TableName() string { return "api_tokens" }
