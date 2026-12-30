// Package api is the JSON API surface: every service's routes under Prefix,
// served by one httpkit.Router that answers unknown paths and methods with the
// shared error shape. It needs only the built services, each of which
// registers its own routes. It serves no probes and no client app, so it can
// be mounted alone. A new service registers in New.
package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

// Prefix is the path every API route lives under.
const Prefix = "/api"

// Surface routes every path under Prefix to the services' API.
type Surface struct {
	handler http.Handler
}

// New has each built service register its routes on one router, reporting
// handler errors to onError. Every response is Cache-Control: no-store,
// unsafe requests from other origins get 403 cross_origin_request, and each
// route runs behind the identity service's authentication, so a handler
// finds the session's user through authn.UserID, and every record logged
// for a request with a session, its summary included, names the user and
// the session (ADR 0056). Every route requires a session unless its service
// registers it as public (HandlePublicFunc): a request without one gets 401
// unauthenticated before the handler runs. A request with a session extends
// it only on a route registered with HandleFunc, whose requests are the
// user's activity. A background route (HandleBackgroundFunc), which the app
// requests on its own, such as the event stream, requires a session without
// extending it (ADR 0065), and a public route resolves the session without
// extending it (ADR 0079). A request may take operationTimeout in total, its
// authentication included, on every route but the event stream's (ADR
// 0077): past it, whatever waits on its context fails, and the answer is a
// 500. New panics when operationTimeout isn't positive.
func New(id *identity.Service, cards *lcards.Service, tel *telemetry.Service, evs *events.Service, operationTimeout time.Duration, onError httpkit.ErrorHandler) *Surface {
	// Authentication passes on a request with a new context, so it runs per
	// route, after the router's mux has set the route's pattern for the request
	// log (see httpkit.NewRouter). It resolves the session and never rejects;
	// requireSession does.
	timeout := httpkit.Timeout(operationTimeout)
	authenticate := id.Authenticate()
	requireSession := httpkit.Before(authn.Require)
	extendSession := id.ExtendSession()
	router := httpkit.NewRouter(httpkit.RouterConfig{
		OnError: onError,
		Routes:  []httpkit.RouteMiddleware{timeout, authenticate, logSession, requireSession, extendSession},
		// No timeout, which would end the event stream: whatever a background
		// route waits on needs a limit of its own (ADR 0077).
		BackgroundRoutes: []httpkit.RouteMiddleware{authenticate, logSession, requireSession},
		PublicRoutes:     []httpkit.RouteMiddleware{timeout, authenticate, logSession},
	})
	id.RegisterRoutes(router)
	cards.RegisterRoutes(router)
	tel.RegisterRoutes(router)
	evs.RegisterRoutes(router)
	return &Surface{
		// Both run before the router's mux, so its 404 and 405 get them too.
		handler: httpkit.Chain(
			httpkit.NoStore(),
			httpkit.AsMiddleware(httpkit.CrossOriginProtection(), onError),
		)(router),
	}
}

// Mount sends every path under Prefix to the API, which answers unknown paths
// and methods with JSON rather than leaving them to another surface. Both
// patterns are needed, or the mux redirects Prefix to Prefix+"/".
func (s *Surface) Mount(mux *http.ServeMux) {
	mux.Handle(Prefix, s.handler)
	mux.Handle(Prefix+"/", s.handler)
}

// logSession adds the user_id and session_id of the request's session to
// its log attribute set (logging.AddAttrs), which every record written for
// the request carries from then on: the summary too, although it's written
// outside the API, on a context that never sees the session (ADR 0056). A
// request without a session gets neither attribute. It only logs the IDs,
// never the token or the email, and never rejects a request.
func logSession(next httpkit.HandlerFunc) httpkit.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		if s, ok := authn.CurrentSession(ctx); ok {
			logging.AddAttrs(ctx, slog.String("user_id", s.UserID), slog.String("session_id", s.ID))
		}
		return next(w, r)
	}
}
