// Package sessions issues the identity service's cookie sessions (ADR 0047).
// A session's token is 32 random bytes, sent to the browser in the session
// cookie as base64url without padding; the Store keeps only its SHA-256
// hash. The endpoints use a Manager; the Store behind it is replaceable.
package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// tokenBytes is the size of a session token before encoding.
const tokenBytes = 32

var tokenEncoding = base64.RawURLEncoding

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
	token, hash := newToken()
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
	http.SetCookie(w, m.cookie(token))
	return s, nil
}

// cookie returns the session cookie carrying token. Max-Age is the absolute
// timeout: no session outlives it, and the server decides earlier expiry.
func (m *Manager) cookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     domain.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(m.policy.AbsoluteTimeout / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// newToken returns a new session token and its SHA-256 hash.
func newToken() (token string, hash []byte) {
	b := make([]byte, tokenBytes)
	_, _ = rand.Read(b) // Never fails; see crypto/rand.Read.
	sum := sha256.Sum256(b)
	return tokenEncoding.EncodeToString(b), sum[:]
}
