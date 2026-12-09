// Package authbridge carries the transitional legacy-to-Laravel login middleware.
package authbridge

import (
	"context"
	"database/sql"
	"errors"
	"time"

	laravelauth "go.laravel.com/auth"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

type sessionStore interface {
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
	DeleteSession(context.Context, string) error
}

// LegacySession upgrades an opaque legacy login cookie into Laravel's
// session auth once, then expires the legacy cookie. Keeping this as
// middleware lets existing browsers migrate without a login-round trip and
// lets every migrated route read one authentication system.
type LegacySession struct {
	Store sessionStore
}

func (m LegacySession) Handle(r *lweb.Request, next lweb.Next) *lweb.Response {
	migrated := false
	if laravelauth.ID(r) == "" {
		cookie, err := r.Cookie("session")
		if err == nil && cookie.Value != "" {
			legacyUser, err := m.Store.SessionUser(r, cookie.Value, legacyweb.SessionTTL)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return lweb.Fail(err)
			}
			if legacyUser != nil {
				user, err := model.Find[models.User](r, legacyUser.ID)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return lweb.Fail(err)
				}
				if err == nil {
					if err := laravelauth.Login(r, &user, false); err != nil {
						return lweb.Fail(err)
					}
					if err := m.Store.DeleteSession(r, cookie.Value); err != nil && !errors.Is(err, store.ErrNotFound) {
						return lweb.Fail(err)
					}
					migrated = true
				}
			}
		}
	}

	res := next(r)
	if migrated {
		res.WithCookie(legacyweb.ExpiredSessionCookie())
	}
	return res
}
