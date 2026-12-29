// Package authenticate implements resolving the session a request carries.
// Every API route runs the handler's Handle before its own handler (see
// Service.Authenticate), which puts the session and its user where
// authn.CurrentSession and authn.UserID read them, and the use that is due
// to be recorded where the extendsession handler reads it (ADR 0060).
package authenticate

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type store interface {
	FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error)
}

// Handler resolves the session cookie of each request it handles.
type Handler struct {
	store         store
	lookupTimeout time.Duration
	policy        domain.SessionPolicy
	now           func() time.Time
}

// NewHandler returns a Handler that finds sessions in s, giving each lookup
// lookupTimeout, and expires them by p on the system clock.
func NewHandler(s store, lookupTimeout time.Duration, p domain.SessionPolicy) *Handler {
	return &Handler{
		store:         s,
		lookupTimeout: lookupTimeout,
		policy:        p,
		now:           time.Now,
	}
}

// Handle returns the request the route should run with. For a request whose
// session cookie holds the token of an unexpired session, that is a request
// whose context carries the session and its user (authn.WithSession).
// When the session's last recorded use is at least
// domain.SessionTouchInterval ago, the context also carries this use, with
// the idle expiry it extends the session to, up to its absolute limit
// (domain.WithSessionUse); a session at its absolute limit counts as
// expired. Handle itself records nothing. For a missing, malformed, unknown
// or expired cookie, Handle returns r itself, anonymous: routes decide
// whether they need a user. A store error is returned as is, with a nil
// request. Handle never writes a response, and never sets or clears the
// cookie.
//
// The lookup has a limit of its own, since the event stream's request has
// none (ADR 0077). It ends with the lookup: the request Handle returns
// doesn't carry it, or it would end the stream.
func (h *Handler) Handle(r *http.Request) (*http.Request, error) {
	tok, ok := domain.SessionToken(r)
	if !ok {
		return r, nil
	}

	ctx := r.Context()
	now := h.now()
	s, err := h.findSession(ctx, findSessionParams{TokenHash: tok.Hash, Now: now})
	if errors.Is(err, kit.ErrNotFound) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}

	if h.policy.NeedsTouch(s.LastSeenAt, now) {
		expiresAt := h.policy.ExpiresAt(s.CreatedAt, now)
		if !expiresAt.After(now) {
			// At its absolute limit: expired, whatever the stored expiry says.
			return r, nil
		}
		ctx = domain.WithSessionUse(ctx, domain.SessionUse{
			ID: s.ID, LastSeenAt: now, ExpiresAt: expiresAt,
		})
	}
	return r.WithContext(authn.WithSession(ctx, authn.Session{ID: s.ID, UserID: s.UserID})), nil
}

// findSession finds the session in the store, within the lookup's limit.
func (h *Handler) findSession(ctx context.Context, p findSessionParams) (findSessionResult, error) {
	ctx, cancel := context.WithTimeout(ctx, h.lookupTimeout)
	defer cancel()
	return h.store.FindSession(ctx, p)
}
