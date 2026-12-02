// Package domain holds the rules, limits and configuration shared by the
// identity endpoints.
package domain

import "errors"

// URL paths of the identity resources.
const (
	UsersPath       = "/api/users"
	CurrentUserPath = UsersPath + "/me"
	SessionsPath    = "/api/sessions"
)

// SessionCookieName is the cookie that carries the session token. The
// __Host- prefix makes browsers accept it only with Secure, Path=/ and no
// Domain, so no subdomain can set it.
const SessionCookieName = "__Host-session"

// ErrEmailTaken reports a registration for an email that has an account.
var ErrEmailTaken = errors.New("email is taken")
