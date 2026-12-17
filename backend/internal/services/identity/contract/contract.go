// Package contract is what identity offers other services (ADR 0066): the
// facts it publishes, through kit/dispatch. They're plain types, which any
// service may import, and the package imports no service, identity
// included.
package contract

// SessionDeleted is published once identity has deleted a session for a
// request: the one a logout ends, or the one a login or a registration
// replaces. The expired sessions its cleanup job deletes aren't published.
type SessionDeleted struct {
	// UserID is the ID of the user whose session it was.
	UserID string
	// SessionID is the ID of the deleted session.
	SessionID string
}
