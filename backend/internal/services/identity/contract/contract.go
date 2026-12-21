// Package contract is what identity offers other services (ADR 0066): the
// events it publishes and the questions it answers, with their answers,
// through kit/dispatch. They're plain types, which any service may import,
// and the package imports no service, identity included. Each event and
// question names itself with DispatchKey, a key that never changes once
// published.
package contract

import "time"

// SessionDeleted is published once identity has deleted a session, for
// every session it deletes, whatever the reason: the one a logout ends, the
// one a login or a registration replaces, and each expired one its cleanup
// job deletes.
type SessionDeleted struct {
	// UserID is the ID of the user whose session it was.
	UserID string
	// SessionID is the ID of the deleted session.
	SessionID string
	// Replaced is whether a login or a registration replaced the session:
	// the client that held it holds a new one, in its place. A session that
	// a logout ended, or that expired, wasn't replaced.
	Replaced bool
}

// DispatchKey names it to kit/dispatch.
func (SessionDeleted) DispatchKey() string { return "identity.session_deleted" }

// IsSessionActive asks whether a user's session is active, and when it
// expires: whether the user UserID has a session SessionID that hasn't
// expired. Identity answers it with an IsSessionActiveAnswer.
type IsSessionActive struct {
	UserID    string
	SessionID string
}

// DispatchKey names it to kit/dispatch.
func (IsSessionActive) DispatchKey() string { return "identity.is_session_active" }

// IsSessionActiveAnswer is identity's answer to IsSessionActive.
type IsSessionActiveAnswer struct {
	// IsActive is whether the session is active: whether ExpiresAt is
	// after the time identity answers at.
	IsActive bool
	// ExpiresAt is when the session expires unless it's used before: the
	// earlier of its idle limit and its absolute end. Each use moves it
	// later, so it's when to ask again, not when the session will end. It
	// has passed for an expired session, and is zero when the user has no
	// such session.
	ExpiresAt time.Time
}
