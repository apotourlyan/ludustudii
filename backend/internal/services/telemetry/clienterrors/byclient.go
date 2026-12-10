package clienterrors

import (
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
)

// ByClient returns the Pick that counts a request reporting client errors
// against its client's own limit (ADR 0057): perUser, keyed by the user,
// when the request has a session (authn.UserID), and perNetwork, keyed by
// httpkit.ClientNetwork, when it hasn't, so IPv6 clients in one /64 share a
// bucket (ADR 0052).
func ByClient(perUser, perNetwork *ratelimit.Keyed) ratelimit.Pick[*http.Request] {
	return func(r *http.Request) (*ratelimit.Keyed, string) {
		if userID, ok := authn.UserID(r.Context()); ok {
			return perUser, userID
		}
		return perNetwork, httpkit.ClientNetwork(r)
	}
}
