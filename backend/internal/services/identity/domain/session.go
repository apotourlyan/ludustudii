package domain

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// SessionCookieName is the cookie that carries the session token. The
// __Host- prefix makes browsers accept it only with Secure, Path=/ and no
// Domain, so no subdomain can set it.
const SessionCookieName = "__Host-session"

// SessionPolicy decides when a session expires: IdleTimeout after its last
// use, and no later than AbsoluteTimeout after its creation. Build one with
// NewSessionPolicy.
type SessionPolicy struct {
	IdleTimeout     time.Duration
	AbsoluteTimeout time.Duration
}

// NewSessionPolicy returns the SessionPolicy for the idle and absolute
// timeouts. It reports each timeout that isn't positive, joined when both
// fail.
func NewSessionPolicy(idle, absolute time.Duration) (SessionPolicy, error) {
	var errs []error
	if idle <= 0 {
		errs = append(errs, fmt.Errorf("validate idle timeout: must be positive, got %v", idle))
	}
	if absolute <= 0 {
		errs = append(errs, fmt.Errorf("validate absolute timeout: must be positive, got %v", absolute))
	}
	if err := errors.Join(errs...); err != nil {
		return SessionPolicy{}, err
	}
	return SessionPolicy{IdleTimeout: idle, AbsoluteTimeout: absolute}, nil
}

// ExpiresAt returns when a session created at createdAt and last used at
// lastSeenAt expires: the earlier of its idle and absolute limits.
func (p SessionPolicy) ExpiresAt(createdAt, lastSeenAt time.Time) time.Time {
	idle := lastSeenAt.Add(p.IdleTimeout)
	absolute := createdAt.Add(p.AbsoluteTimeout)
	if idle.Before(absolute) {
		return idle
	}
	return absolute
}

// SessionCookie returns the session cookie carrying token. It is the one
// place the cookie's attributes are set, so every endpoint that sets the
// cookie sets the same one. Max-Age is p's absolute timeout: no session
// outlives it, and the server decides earlier expiry.
func SessionCookie(token string, p SessionPolicy) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(p.AbsoluteTimeout / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}
