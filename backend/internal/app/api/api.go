// Package api is the JSON API surface: every service's routes under Prefix,
// served by one httpkit.API that answers unknown paths and methods with the
// shared error shape. It needs only the built services, each of which
// registers its own routes. It serves no probes and no client app, so it can
// be mounted alone. A new service registers in New.
package api

import (
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
)

// Prefix is the path every API route lives under.
const Prefix = "/api"

// Surface routes every path under Prefix to the services' API.
type Surface struct {
	handler http.Handler
}

// New has each built service register its routes on one API, reporting
// handler errors to onError. Every response is Cache-Control: no-store,
// unsafe requests from other origins get 403 cross_origin_request, and each
// route runs behind the identity service's authentication, so a handler
// finds the session's user through authn.UserID. Every route requires a
// session unless its service registers it as public (HandlePublicFunc): a
// request without one gets 401 unauthenticated before the handler runs.
func New(id *identity.Service, cards *lcards.Service, onError httpkit.ErrorHandler) *Surface {
	// Authentication passes on a request with a new context, so it runs per
	// route, after the API's mux has set the route's pattern for the request
	// log (see httpkit.NewAPI). It resolves the user and never rejects;
	// Protected rejects a request without one on the routes that need it.
	api := httpkit.NewAPI(httpkit.APIConfig{
		OnError:   onError,
		Route:     []httpkit.Middleware{id.Authenticate(onError)},
		Protected: []httpkit.Middleware{httpkit.Before(authn.Require, onError)},
	})
	id.RegisterRoutes(api)
	cards.RegisterRoutes(api)
	return &Surface{
		handler: httpkit.Chain(
			httpkit.NoStore(),
			httpkit.CrossOriginProtection(onError),
		)(api),
	}
}

// Mount sends every path under Prefix to the API, which answers unknown paths
// and methods with JSON rather than leaving them to another surface. Both
// patterns are needed, or the mux redirects Prefix to Prefix+"/".
func (s *Surface) Mount(mux *http.ServeMux) {
	mux.Handle(Prefix, s.handler)
	mux.Handle(Prefix+"/", s.handler)
}
