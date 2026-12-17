// Package contract is what identity offers other services (ADR 0066): the
// events it publishes and the questions it answers, with their replies,
// through kit/dispatch. They're plain types, which any service may import,
// and the package imports no service, identity included.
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

// IsSessionActive asks whether a user's session is active: whether the user
// UserID has a session SessionID that hasn't expired. Identity answers it
// with an IsSessionActiveReply.
type IsSessionActive struct {
	UserID    string
	SessionID string
}

// IsSessionActiveReply is identity's reply to IsSessionActive.
type IsSessionActiveReply struct {
	// Active is whether the session is active.
	Active bool
}
