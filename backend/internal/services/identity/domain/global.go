// Package domain holds the rules and configuration shared by the identity
// endpoints.
package domain

import "errors"

// URL paths of the identity resources.
const (
	UsersPath       = "/api/users"
	CurrentUserPath = UsersPath + "/me"
)

// ErrEmailTaken reports a registration for an email that has an account.
var ErrEmailTaken = errors.New("email is taken")
