package clienterrors

import (
	"context"
	"log/slog"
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

// ServerEpisodes logs to log, at warn level, when the server-wide limit on
// client error reports starts refusing and when it allows again, with the
// number it refused meanwhile (ADR 0057). The second record comes with the
// next request allowed, however late after the refusals. The records use
// context.Background(): an episode is about the server, not the request
// that started or ended it.
func ServerEpisodes(log *slog.Logger) ratelimit.Episodes {
	return ratelimit.Episodes{
		Refusing: func() {
			log.LogAttrs(context.Background(), slog.LevelWarn,
				"Client error reports refused by the server-wide limit")
		},
		Allowed: func(refused int64) {
			log.LogAttrs(context.Background(), slog.LevelWarn,
				"Client error reports allowed again by the server-wide limit",
				slog.Int64("refused", refused))
		},
	}
}
