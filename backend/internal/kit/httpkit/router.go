package httpkit

import (
	"net/http"
	"slices"
)

// Router serves its routes from its own http.ServeMux and reports errors,
// its routes' and its own, through a shared ErrorHandler. The mux still
// decides 404 and 405, so method patterns like "GET /items/due" and
// "GET /items/{id}" coexist and the Allow header lists the methods the mux
// knows for the path; Router only replaces the mux's plain-text bodies with
// ErrNotFound and ErrMethodNotAllowed.
type Router struct {
	mux     *http.ServeMux
	onError ErrorHandler
	// routes, background and public are RouterConfig's Routes, BackgroundRoutes
	// and PublicRoutes.
	routes, background, public []RouteMiddleware
}

// RouterConfig configures a Router.
type RouterConfig struct {
	// OnError reports the errors of every route, its middleware's included,
	// and the Router's own 404 and 405.
	OnError ErrorHandler
	// Routes is what a route registered with HandleFunc runs, complete and in
	// order, before the route's own middleware. It must not be empty: its
	// routes would be open to anonymous requests.
	Routes []RouteMiddleware
	// BackgroundRoutes is the same for HandleBackgroundFunc, and must not be
	// empty either.
	BackgroundRoutes []RouteMiddleware
	// PublicRoutes is the same for HandlePublicFunc. It may be empty.
	PublicRoutes []RouteMiddleware
}

// NewRouter returns a Router with an empty mux, configured by cfg. Route
// middleware runs after the mux has matched the route. A middleware that
// passes on a new request, such as one with a richer context
// (r.WithContext), would otherwise hide the route's pattern, which the mux
// sets on the request, from request logging, which reads it from the
// request it passed in. Unmatched requests (404 and 405) run none of it.
//
// NewRouter panics when cfg.OnError is nil, or cfg.Routes or
// cfg.BackgroundRoutes is empty: all are wiring errors. It can't tell whether
// a list that isn't empty requires a session (ADR 0078).
func NewRouter(cfg RouterConfig) *Router {
	if cfg.OnError == nil {
		panic("httpkit.NewRouter: RouterConfig.OnError is nil")
	}
	if len(cfg.Routes) == 0 {
		panic("httpkit.NewRouter: RouterConfig.Routes is empty, which would leave its routes open")
	}
	if len(cfg.BackgroundRoutes) == 0 {
		panic("httpkit.NewRouter: RouterConfig.BackgroundRoutes is empty, which would leave its routes open")
	}
	return &Router{
		mux:        http.NewServeMux(),
		onError:    cfg.OnError,
		routes:     slices.Clone(cfg.Routes),
		background: slices.Clone(cfg.BackgroundRoutes),
		public:     slices.Clone(cfg.PublicRoutes),
	}
}

// HandleFunc registers h for an http.ServeMux pattern, behind the Router's
// Routes middleware and then the route's own, in order, and adapts them
// together, so an error from any of them goes to the Router's ErrorHandler. A
// GET pattern also serves HEAD. It's for requests that are the user's
// activity, which is most routes. Use HandleBackgroundFunc for a route that
// needs a session but isn't the user's activity, and HandlePublicFunc for one
// that's open to anonymous requests.
func (rt *Router) HandleFunc(pattern string, h HandlerFunc, own ...RouteMiddleware) {
	rt.handle(pattern, h, slices.Concat(rt.routes, own))
}

// HandleBackgroundFunc registers h like HandleFunc, behind the Router's
// BackgroundRoutes middleware instead. It's for requests the app makes on its
// own, which need a session but aren't the user's activity, such as the event
// stream.
func (rt *Router) HandleBackgroundFunc(pattern string, h HandlerFunc, own ...RouteMiddleware) {
	rt.handle(pattern, h, slices.Concat(rt.background, own))
}

// HandlePublicFunc registers h like HandleFunc, behind the Router's
// PublicRoutes middleware instead. It's for routes open to anonymous requests.
func (rt *Router) HandlePublicFunc(pattern string, h HandlerFunc, own ...RouteMiddleware) {
	rt.handle(pattern, h, slices.Concat(rt.public, own))
}

// handle registers h for pattern behind middlewares, adapted once.
func (rt *Router) handle(pattern string, h HandlerFunc, middlewares []RouteMiddleware) {
	rt.mux.Handle(pattern, AsHandler(wrap(h, middlewares...), rt.onError))
}

// ServeHTTP serves the request through the Router's mux with ServeMux, so
// the mux's 404 and 405 go to the Router's ErrorHandler.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ServeMux(rt.mux, rt.onError).ServeHTTP(w, r)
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
