// Package authn carries the authenticated session through a request: its ID
// and its user's. The identity service's authenticate handler resolves the
// session and calls WithSession; other services read the user with UserID,
// never through identity, and pass it on explicitly. Require rejects a
// request that carries no session, and the API runs it on every route that
// needs one. It answers who the user is, never what they may do:
// authorization stays in each service.
package authn

import (
	"context"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

// Session is the session a request authenticated with: its ID, and the ID
// of the user it belongs to. The ID names the session; only the token in the
// session cookie authenticates, so the ID is safe to log.
type Session struct {
	ID     string
	UserID string
}

type sessionKey struct{}

// WithSession returns a copy of ctx that carries s. The session and its user
// are set together, so a request with a user always has the session it came
// with (ADR 0056). A session missing either ID leaves the request
// anonymous.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

// CurrentSession returns the session the request authenticated with from
// ctx, which holds the session's ID and its user's together, and false for
// an anonymous request.
func CurrentSession(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	if !ok || s.ID == "" || s.UserID == "" {
		return Session{}, false
	}
	return s, true
}

// UserID returns the authenticated user's ID from ctx, and false for an
// anonymous request. It is CurrentSession for the services that need only
// the user.
func UserID(ctx context.Context) (string, bool) {
	s, ok := CurrentSession(ctx)
	return s.UserID, ok
}

// Require returns r when it carries a session (see UserID), or
// httpkit.ErrUnauthenticated: no WWW-Authenticate is sent, since cookie
// sessions have no registered scheme. It is a RequestFunc: the API runs it
// on protected routes through httpkit.Before.
func Require(r *http.Request) (*http.Request, error) {
	if _, ok := UserID(r.Context()); !ok {
		return nil, httpkit.ErrUnauthenticated
	}
	return r, nil
}
