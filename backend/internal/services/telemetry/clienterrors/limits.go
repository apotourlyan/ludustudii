package clienterrors

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
)

// serverKey is the one key of the server-wide limit.
const serverKey = "server"

// Limits are the limits on requests that report client errors (ADR 0057):
// per user, per client network and for the whole server. It is safe for
// concurrent use.
type Limits struct {
	perUser    *ratelimit.Keyed
	perNetwork *ratelimit.Keyed
	server     *ratelimit.Keyed
	log        *slog.Logger

	// mu makes checking and taking tokens one step, so concurrent requests
	// can't pass on the same last token, and guards refused.
	mu sync.Mutex
	// refused counts the requests the server-wide limit has refused since
	// it started refusing; it is 0 while the limit allows.
	refused int
}

// NewLimits returns Limits that apply perUser to requests with a session,
// keyed by the user, perNetwork to requests without one, keyed by
// httpkit.ClientNetwork, and server to every request, under one key. They
// log the server-wide limit's stretches of refusals to log.
func NewLimits(log *slog.Logger, perUser, perNetwork, server *ratelimit.Keyed) *Limits {
	return &Limits{perUser: perUser, perNetwork: perNetwork, server: server, log: log}
}

// Allow reports whether r may report client errors at now, and when it may
// not, how long until it may. It checks r against its own limit, per user
// when r has a session (authn.UserID) and per client network when it
// hasn't, and then against the server-wide limit. A request either limit
// refuses uses up neither; one both allow takes a token from each, once
// however many reports it carries.
//
// When the server-wide limit refuses a request after allowing, Allow logs
// one warning, and when it allows one again, one info record with the
// number of requests it refused meanwhile, both with r's context; never a
// record per refusal. Requests refused by their own limit don't reach the
// server-wide one, so they don't count.
func (l *Limits) Allow(r *http.Request, now time.Time) (bool, time.Duration) {
	ctx := r.Context()
	own, key := l.perNetwork, httpkit.ClientNetwork(r)
	if userID, ok := authn.UserID(ctx); ok {
		own, key = l.perUser, userID
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if ok, wait := own.Check(key, now); !ok {
		return false, wait
	}
	if ok, wait := l.server.Check(serverKey, now); !ok {
		if l.refused == 0 {
			l.log.LogAttrs(ctx, slog.LevelWarn, "Client error reports refused by the server-wide limit")
		}
		l.refused++
		return false, wait
	}
	if l.refused > 0 {
		l.log.LogAttrs(ctx, slog.LevelInfo, "Client error reports allowed again by the server-wide limit",
			slog.Int("refused", l.refused))
		l.refused = 0
	}
	own.Take(key, now)
	l.server.Take(serverKey, now)
	return true, 0
}
