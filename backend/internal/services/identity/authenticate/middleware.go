// Package authenticate implements resolving the session a request carries:
// middleware that every API route runs behind, which puts the session's user
// where authn.UserID reads it and extends the session while it's used.
package authenticate

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type store interface {
	FindSession(ctx context.Context, tokenHash []byte, now time.Time) (findSessionResult, error)
	TouchSession(ctx context.Context, id string, lastSeenAt, expiresAt time.Time) error
}

// Middleware resolves the session cookie of each request it wraps.
type Middleware struct {
	store   store
	policy  domain.SessionPolicy
	onError httpkit.ErrorHandler
	now     func() time.Time
}

// NewMiddleware returns a Middleware that finds sessions and records their
// use in s, expires them by p on the system clock, and reports store errors
// to onError.
func NewMiddleware(s store, p domain.SessionPolicy, onError httpkit.ErrorHandler) *Middleware {
	return &Middleware{
		store:   s,
		policy:  p,
		onError: onError,
		now:     time.Now,
	}
}

// Wrap returns next behind the session lookup. For a request whose session
// cookie holds the token of an unexpired session, next gets a request whose
// context carries the session's user for authn.UserID. When the session's
// last recorded use is at least domain.SessionTouchInterval ago, Wrap
// records this use, which extends its idle expiry up to its absolute limit;
// a session at its absolute limit counts as expired. A missing, malformed,
// unknown or expired cookie leaves the request anonymous: routes decide
// whether they need a user. A store error goes to onError, and next doesn't
// run. Wrap never sets or clears the cookie.
func (m *Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := m.resolve(r)
		if err != nil {
			m.onError(w, r, err)
			return
		}
		if userID != "" {
			r = r.WithContext(authn.WithUserID(r.Context(), userID))
		}
		next.ServeHTTP(w, r)
	})
}

// resolve returns the user of the unexpired session r carries, recording
// its use when it needs a touch, or "" when r is anonymous.
func (m *Middleware) resolve(r *http.Request) (string, error) {
	tok, ok := domain.SessionToken(r)
	if !ok {
		return "", nil
	}

	ctx := r.Context()
	now := m.now()
	s, err := m.store.FindSession(ctx, tok.Hash, now)
	if errors.Is(err, kit.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	if !m.policy.NeedsTouch(s.LastSeenAt, now) {
		return s.UserID, nil
	}
	expiresAt := m.policy.ExpiresAt(s.CreatedAt, now)
	if !expiresAt.After(now) {
		// At its absolute limit: expired, whatever the stored expiry says.
		return "", nil
	}
	if err := m.store.TouchSession(ctx, s.ID, now, expiresAt); err != nil {
		return "", err
	}
	return s.UserID, nil
}
