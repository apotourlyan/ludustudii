package domain

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
)

// SessionCookieName is the cookie that carries the session token. The
// __Host- prefix makes browsers accept it only with Secure, Path=/ and no
// Domain, so no subdomain can set it.
const SessionCookieName = "__Host-session"

// SessionTouchInterval is how often a session's use is recorded at most: a
// request records it, extending the idle expiry, only when the last recorded
// use is at least this long ago. ADR 0047 sets it to a minute.
const SessionTouchInterval = time.Minute

// SessionCleanupInterval is how often expired sessions are deleted.
// Authentication already rejects a session once it expires, so deleting it
// only keeps the sessions table small, and hourly is often enough. Like
// SessionTouchInterval, it is a constant rather than configuration.
const SessionCleanupInterval = time.Hour

// SessionPolicy decides when a session expires: the idle timeout after its
// last use, and no later than the absolute timeout after its creation. Its
// fields are unexported, so only NewSessionPolicy builds one, and a zero or
// unchecked policy can't be built outside domain.
type SessionPolicy struct {
	idleTimeout     time.Duration
	absoluteTimeout time.Duration
}

// NewSessionPolicy returns the SessionPolicy for the idle and absolute
// timeouts. The idle timeout must be positive, and the absolute one at least
// a second: it is the cookie's Max-Age, which counts whole seconds, and a
// Max-Age of 0 would make the cookie last only the browser session. It
// reports each invalid timeout, joined when both fail.
func NewSessionPolicy(idle, absolute time.Duration) (SessionPolicy, error) {
	var errs []error
	if idle <= 0 {
		errs = append(errs, fmt.Errorf("validate idle timeout: must be positive, got %v", idle))
	}
	if absolute < time.Second {
		errs = append(errs, fmt.Errorf("validate absolute timeout: must be at least 1s, got %v", absolute))
	}
	if err := errors.Join(errs...); err != nil {
		return SessionPolicy{}, err
	}
	return SessionPolicy{idleTimeout: idle, absoluteTimeout: absolute}, nil
}

// EndsAt returns when a session created at createdAt ends however it is
// used: the absolute timeout after its creation. Unlike ExpiresAt, it never
// moves, so using the app can't push it back.
func (p SessionPolicy) EndsAt(createdAt time.Time) time.Time {
	return createdAt.Add(p.absoluteTimeout)
}

// ExpiresAt returns when a session created at createdAt and last used at
// lastSeenAt expires: the earlier of its idle limit and its end (EndsAt).
func (p SessionPolicy) ExpiresAt(createdAt, lastSeenAt time.Time) time.Time {
	idle := lastSeenAt.Add(p.idleTimeout)
	absolute := p.EndsAt(createdAt)
	if idle.Before(absolute) {
		return idle
	}
	return absolute
}

// NeedsTouch reports whether a session last used at lastSeenAt should record
// a use at now: when now is at least SessionTouchInterval after lastSeenAt.
// A clock that went back records none.
func (p SessionPolicy) NeedsTouch(lastSeenAt, now time.Time) bool {
	return now.Sub(lastSeenAt) >= SessionTouchInterval
}

// SessionCookie returns the session cookie carrying value, a token's Value.
// Together with ExpiredSessionCookie, it is the one place the cookie's
// attributes are set, so every endpoint that sets or expires the cookie uses
// the same ones. Max-Age is p's absolute timeout: no session outlives it, and
// the server decides earlier expiry.
func SessionCookie(value string, p SessionPolicy) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(p.absoluteTimeout / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// ExpiredSessionCookie returns the session cookie with SessionCookie's name
// and attributes, an empty value and a negative MaxAge, which Go sends as
// Max-Age=0, so the browser deletes the cookie.
func ExpiredSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// SessionToken returns the token in r's session cookie, and false when r has
// no session cookie or its value isn't a token (see token.Parse).
func SessionToken(r *http.Request) (token.Token, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		return token.Token{}, false
	}
	return token.Parse(c.Value)
}

// SessionTokenHash returns the hash of the token in r's session cookie, and
// nil when SessionToken finds none.
func SessionTokenHash(r *http.Request) []byte {
	tok, ok := SessionToken(r)
	if !ok {
		return nil
	}
	return tok.Hash
}
