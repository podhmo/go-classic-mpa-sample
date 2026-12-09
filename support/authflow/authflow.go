// Package authflow owns the production browser authentication flow rules:
// input bounds, throttling delay, and same-site return targets.
package authflow

import (
	"net/url"
	"strings"
	"time"
)

const (
	// MaxNameRunes caps the account name (login name = display name).
	MaxNameRunes = 100
	// MinPasswordRunes is the only password complexity rule — a local app
	// needs no more.
	MinPasswordRunes = 8
	// MaxPasswordBytes is bcrypt's input limit. rule.Max counts characters,
	// so this byte limit is checked separately.
	MaxPasswordBytes = 72
	// FailedLoginDelay slows online brute-forcing and reduces the timing gap
	// between "no such user" and "wrong password".
	FailedLoginDelay = 200 * time.Millisecond
)

// AuthURL carries the sanitized return target across the login/register
// footer link so switching account modes does not lose it.
func AuthURL(path, next string) string {
	return path + "?next=" + url.QueryEscape(next)
}

// SafeNext limits the post-login redirect to same-site paths; anything else
// falls back to /issues. Backslashes are rejected because browsers normalize
// "/\host" to "//host", which again resolves off-site.
func SafeNext(raw string) string {
	if raw != "" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.ContainsRune(raw, '\\') {
		return raw
	}
	return "/issues"
}
