package domain

import (
	"context"
	"time"
)

// SessionUse is a use of a session that is due to be recorded: the session
// with ID, used at LastSeenAt, and the idle expiry the use extends it to.
type SessionUse struct {
	ID         string
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

type sessionUseKey struct{}

// WithSessionUse returns a copy of ctx that carries u. The authenticate
// handler sets it when a request's session is due to have its use
// recorded, and the extendsession handler records it (ADR 0060).
func WithSessionUse(ctx context.Context, u SessionUse) context.Context {
	return context.WithValue(ctx, sessionUseKey{}, u)
}

// PendingSessionUse returns the use ctx carries, and false when it carries
// none: the request is anonymous, or its session's use was recorded
// recently.
func PendingSessionUse(ctx context.Context) (SessionUse, bool) {
	u, ok := ctx.Value(sessionUseKey{}).(SessionUse)
	return u, ok
}
