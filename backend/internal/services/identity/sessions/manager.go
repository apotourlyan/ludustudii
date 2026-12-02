// Package sessions issues the identity service's cookie sessions (ADR 0047).
// A session's token comes from token.New and is sent to the browser in the
// session cookie; the Store keeps only its hash. The endpoints use a
// Manager; the Store behind it is replaceable.
package sessions

import (
	"context"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// Manager starts sessions under a Policy and a clock.
type Manager struct {
	store  Store
	policy Policy
	now    func() time.Time
}

// NewManager returns a Manager that keeps sessions in store, expiring them by
// policy on the system clock.
func NewManager(store Store, policy Policy) *Manager {
	return &Manager{store: store, policy: policy, now: time.Now}
}

// Start creates a session for userID, last used now, and sets its cookie on
// w. When the store fails, it returns the error and sets no cookie.
func (m *Manager) Start(ctx context.Context, w http.ResponseWriter, userID string) (Session, error) {
	tok, hash := token.New()
	now := m.now()
	s, err := m.store.Create(ctx, NewSession{
		UserID:     userID,
		TokenHash:  hash,
		LastSeenAt: now,
		ExpiresAt:  m.policy.ExpiresAt(now, now),
	})
	if err != nil {
		return Session{}, err
	}
	http.SetCookie(w, m.cookie(tok))
	return s, nil
}

// cookie returns the session cookie carrying value, a session token. Max-Age is the absolute
// timeout: no session outlives it, and the server decides earlier expiry.
func (m *Manager) cookie(value string) *http.Cookie {
	return &http.Cookie{
		Name:     domain.SessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(m.policy.AbsoluteTimeout / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}
