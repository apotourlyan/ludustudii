// Package authn carries the authenticated user through a request. The
// identity service's authenticate handler resolves the session and calls
// WithUserID; other services read the user with UserID, never through
// identity, and pass it on explicitly. It answers who the user is, never what they may do:
// authorization stays in each service.
package authn

import "context"

type userIDKey struct{}

// WithUserID returns a copy of ctx that carries the authenticated user's ID.
// An empty ID leaves the request anonymous.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey{}, userID)
}

// UserID returns the authenticated user's ID from ctx, and false for an
// anonymous request.
func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDKey{}).(string)
	return id, ok && id != ""
}
