# 0060. Middleware before routing and per route

- Status: Accepted, Amended by
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (background
  routes, which require a session without extending it),
  [0068](0068-registration-creates-an-account-and-no-session.md) (a
  registration replaces no session: it's refused when it carries one),
  [0078](0078-one-middleware-list-per-kind-of-route.md) (the API takes one
  complete list of route middleware per kind of route)
- Date: 2026-12-12
- Tags: back-end, architecture, api
- Amends: [0029](0029-http-surfaces-composed-in-one-place.md) (the shared
  front's middleware chain),
  [0047](0047-cookie-sessions-and-cross-site-request-protection.md) (which
  uses extend a session) and [0057](0057-client-app-error-reports.md)
  (reports don't extend one)

## Context

All middleware is `httpkit.Middleware`, `func(http.Handler) http.Handler`,
which can't return an error. Every middleware that can fail therefore takes
the central error handler as an argument (`BodyLimit(limit, onError)`,
`Before(f, onError)`, `CrossOriginProtection(onError)`, identity's
`Authenticate(onError)`), and whoever applies it must have one. The router
and the API surface do ([0029](0029-http-surfaces-composed-in-one-place.md)),
services don't.

A route can't be given middleware of its own either: `HandleFunc` and
`HandlePublicFunc` take only a handler. So the client error endpoint
applies its 64 KiB body limit by hand inside its handler, repeating
`BodyLimit`, because its service never gets the error handler that
`BodyLimit` needs ([0057](0057-client-app-error-reports.md)).

Authentication runs on every API route and records the session's use,
which extends its idle expiry
([0047](0047-cookie-sessions-and-cross-site-request-protection.md)). A
client error report carries the session cookie, so a tab that reports
failures on its own keeps an idle session alive, which 0057 accepted until
routes could choose.

Some middleware must stay on `http.Handler`: the root chain wraps the client
app's files and the probes as well as the API, the request logger needs the
response written, errors included, before it logs the status, and the
API's own 404 and 405 must get `Cache-Control: no-store` and the
cross-origin check like any API response.

## Decision

### Two kinds, split where the API routes

- **`httpkit.Middleware` runs before routing**:
  `func(http.Handler) http.Handler`, around the root mux (recovery, request
  IDs, the request logger, the server-wide body limit) and around the API's
  mux (`NoStore`, cross-origin protection). It reaches every request,
  matched or not.
- **`httpkit.RouteMiddleware` runs after the API's mux has matched a
  route**: `func(HandlerFunc) HandlerFunc`, which returns its errors like a
  handler and never takes the error handler. The API adapts each route
  once, its middleware and handler together, so an error from any step
  becomes a response where a handler's does.
- **A route's steps run in this order**: the API's `Route` middleware, its
  `Protected` middleware on a route registered with `HandleFunc`, the
  route's own middleware, then the handler. `APIConfig.Route` and
  `Protected` are `[]RouteMiddleware`, and `HandleFunc` and
  `HandlePublicFunc` take the route's own as `...RouteMiddleware`.
- **Middleware that can fail is route middleware.** `BodyLimit(limit)`,
  `Before(f)` and `CrossOriginProtection()` return route middleware.
  `httpkit.AsMiddleware(m, onError)` runs one before routing, as the
  router does with the server-wide body limit and the API surface with
  cross-origin protection. Only the router and the API surface, which
  hold the error handler, call it. `Recover(onError)` is the one
  middleware that takes the error handler itself: it turns panics into
  errors, around everything else, rather than failing on its own.
- **The client error route's limit is its own middleware**, given at
  registration (`httpkit.BodyLimit(domain.MaxBodyBytes)` after the
  handler), and its handler has no body limit code.

### Only routes that require a session extend it

- **Authentication resolves the session and records nothing.**
  identity's `Authenticate()` is route middleware in `Route`: it finds the
  session the cookie carries and puts it in the request's context, as
  before, and notes the use to record when the session was last recorded
  `SessionTouchInterval` ago or more.
- **Recording the use is a step of its own**, identity's `ExtendSession()`,
  in `Protected` after `authn.Require`: it records the use authentication
  noted, extending the idle expiry, and a store error fails the request
  before the handler runs, as authentication's did.
- **Public routes resolve the session without extending it**: registration
  and login replace it, logout deletes it, and client error reports
  (`POST /api/client-errors`) only log who sent them, so a tab reporting
  failures no longer keeps an idle session alive.

## Alternatives considered

- **One kind, with the error handler passed in** (until now). Every
  middleware that fails repeats the argument, and a service can't give a
  route its own limit without being handed the error handler.
- **Route middleware everywhere.** The root chain wraps the client app and
  the probes, which aren't API routes, and the logger must run after the
  error handler has written; a 404 or 405 would also skip cross-origin
  protection and `NoStore`.
- **A route's own opt-out of extending, such as an `authn.KeepIdle` step.**
  It runs after authentication, so the use would have to be recorded after
  the handler, where a failed write can no longer change the response.
- **A third `APIConfig` list after the route's own middleware**, for the
  step that records the use. Another place to read the order from, for one
  step that `Protected` can hold.

## Consequences

- A route's own middleware is one argument at registration; services never
  need the error handler.
- A public route never extends the session it finds. A public route that
  should, such as a page open to anyone that shows the user's own data,
  would get `ExtendSession` as its own middleware from the composition
  root; none exists.
- A route's own middleware runs before its handler, so the client error
  route refuses a body declared over its limit before counting the request
  against its rate limits.
- Tests cover the order: `httpkit`'s API tests the route's steps, and the
  router's the chain before routing around them.
