package httpkit

import (
	"net/http"
	"slices"
)

// API serves the API routes from its own http.ServeMux and reports errors,
// its routes' and its own, through a shared ErrorHandler. The mux still
// decides 404 and 405, so method patterns like "GET /items/due" and
// "GET /items/{id}" coexist and the Allow header lists the methods the mux
// knows for the path; API only replaces the mux's plain-text bodies with
// ErrNotFound and ErrMethodNotAllowed.
type API struct {
	mux     *http.ServeMux
	onError ErrorHandler
	// public is APIConfig.Route: every route runs it, public or protected.
	public []RouteMiddleware
	// protected is APIConfig.Protected: routes registered with HandleFunc
	// run it after public.
	protected []RouteMiddleware
}

// APIConfig configures an API.
type APIConfig struct {
	// OnError reports the errors of every route, its middleware's included,
	// and the API's own 404 and 405.
	OnError ErrorHandler
	// Route wraps every matched route, in order, after the mux has matched
	// it (see NewAPI for why).
	Route []RouteMiddleware
	// Protected wraps every route registered with HandleFunc, in order,
	// inside Route; routes registered with HandlePublicFunc skip it. It must
	// not be empty: an API without it would leave every route open.
	Protected []RouteMiddleware
}

// NewAPI returns an API with an empty mux, configured by cfg. Route
// middleware runs after the mux has matched the route. A middleware that
// passes on a new request, such as one with a richer context
// (r.WithContext), would otherwise hide the route's pattern, which the mux
// sets on the request, from request logging, which reads it from the
// request it passed in. Unmatched requests (404 and 405) run neither Route
// nor Protected.
//
// NewAPI panics when cfg.OnError is nil or cfg.Protected is empty: both are
// wiring errors, and an API without protection would fail open.
func NewAPI(cfg APIConfig) *API {
	if cfg.OnError == nil {
		panic("httpkit.NewAPI: APIConfig.OnError is nil")
	}
	if len(cfg.Protected) == 0 {
		panic("httpkit.NewAPI: APIConfig.Protected is empty, which would leave every route open")
	}
	return &API{
		mux:       http.NewServeMux(),
		onError:   cfg.OnError,
		public:    slices.Clone(cfg.Route),
		protected: slices.Clone(cfg.Protected),
	}
}

// HandleFunc registers h for an http.ServeMux pattern behind the API's
// Route and then Protected middleware, then the route's own, in order, and
// adapts them together, so an error from any of them goes to the API's
// ErrorHandler. A GET pattern also serves HEAD. Use HandlePublicFunc for a
// route that's open to anonymous requests.
func (a *API) HandleFunc(pattern string, h HandlerFunc, own ...RouteMiddleware) {
	a.handle(pattern, h, slices.Concat(a.public, a.protected, own))
}

// HandlePublicFunc registers h like HandleFunc, behind the API's Route
// middleware and then the route's own: the route skips Protected, so it's
// open to anonymous requests. Use HandleFunc for every other route.
func (a *API) HandlePublicFunc(pattern string, h HandlerFunc, own ...RouteMiddleware) {
	a.handle(pattern, h, slices.Concat(a.public, own))
}

// handle registers h for pattern behind middlewares, adapted once.
func (a *API) handle(pattern string, h HandlerFunc, middlewares []RouteMiddleware) {
	a.mux.Handle(pattern, AsHandler(wrap(h, middlewares...), a.onError))
}

// ServeHTTP serves the request through the API's mux with ServeMux, so the
// mux's 404 and 405 go to the API's ErrorHandler.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ServeMux(a.mux, a.onError).ServeHTTP(w, r)
}

// ServeMux returns a handler that serves requests through mux, like mux itself,
// except that the mux's own 404 and 405 go to onError as ErrNotFound, or as
// ErrMethodNotAllowed with the mux's Allow header, instead of its plain-text
// bodies. http.ServeMux has no hook for those answers, so the handler asks the
// mux first (mux.Handler). When no pattern matches, it runs the handler the
// mux picked against a probe to read the status and Allow header. Anything
// other than a 404 or 405, such as the mux's redirect to a cleaned path, which
// has no pattern when the cleaned path doesn't match either, is served by the
// mux. Matched requests go through mux.ServeHTTP, which sets the pattern and
// path values on the request.
func ServeMux(mux *http.ServeMux, onError ErrorHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, pattern := mux.Handler(r); pattern == "" {
			p := &probe{header: http.Header{}}
			h.ServeHTTP(p, r)
			switch p.status {
			case http.StatusMethodNotAllowed:
				w.Header().Set("Allow", p.header.Get("Allow"))
				onError(w, r, ErrMethodNotAllowed)
				return
			case http.StatusNotFound:
				onError(w, r, ErrNotFound)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// probe records the status and headers a handler writes and discards its body.
type probe struct {
	header http.Header
	status int
}

func (p *probe) Header() http.Header { return p.header }

func (p *probe) Write(b []byte) (int, error) {
	if p.status == 0 {
		p.status = http.StatusOK
	}
	return len(b), nil
}

func (p *probe) WriteHeader(status int) {
	if p.status == 0 {
		p.status = status
	}
}
