# 0079. API middleware, the request's time limit and session use

- Status: Accepted
- Date: 2026-12-30
- Tags: back-end, architecture, security, api
- Consolidates:
  [0060](archive/0060-middleware-before-routing-and-per-route.md),
  [0078](archive/0078-one-middleware-list-per-kind-of-route.md)
- Amends: [0029](0029-http-surfaces-composed-in-one-place.md) (two kinds of
  middleware),
  [0047](0047-cookie-sessions-and-cross-site-request-protection.md) (only the
  user's activity extends a session),
  [0057](0057-client-app-error-reports.md) (reports don't extend one),
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (a background
  route runs a complete list of its own),
  [0068](0068-registration-creates-an-account-and-no-session.md) (what it
  changed in 0060 is stated here) and
  [0077](0077-one-time-limit-for-work-that-uses-the-database.md) (the event
  stream's request has the limit until the stream starts, in place of a
  limit on its login check and a write deadline of its own; a request's
  limit is a timer, not a context deadline)

## Context

Some middleware must reach every request. The client app's files and the
probes need request IDs and logging as much as the API does, and the API's own
404 and 405 need `Cache-Control: no-store` and the cross-origin check. Other
middleware needs a matched route, can fail, or belongs to one route, and
services don't hold the central error handler.

API routes differ in who calls them. Most requests are the user's activity.
The app sends others on its own, such as the event stream's, and some routes
are open to anyone. If every request extended its session, an open tab
would keep an idle one alive.

A request needs a time limit, but an event stream has to outlive it. Opening
the stream doesn't: that is ordinary work on the database.

## Decision

### Two kinds of middleware

- **`httpkit.Middleware` runs before routing**, around a mux, so it reaches
  every request, matched or not: in the request pipeline, around the root
  mux, and in the API surface, around its `httpkit.Router`.
- **`httpkit.RouteMiddleware` runs once the router has matched a route.** It
  returns its errors like a handler and never takes the error handler. The
  router adapts a route's middleware and handler together, so an error from
  any step is answered the same way.
- **Middleware that can fail is route middleware.** `httpkit.AsMiddleware`
  runs one before routing; only the pipeline and the API surface, which hold
  the error handler, call it. `Recover` alone takes the error handler itself,
  since it turns panics into errors.

### One list per kind of route

`httpkit.RouterConfig` has a complete list, in order, for each kind of route.
The route's own middleware, given when it's registered, follows the list.

| List | Registered with | Steps |
| --- | --- | --- |
| `Routes` | `HandleFunc` | timeout, authenticate, log the session, require a session, extend it |
| `BackgroundRoutes` | `HandleBackgroundFunc` | timeout, authenticate, log the session, require a session |
| `PublicRoutes` | `HandlePublicFunc` | timeout, authenticate, log the session |

`api.New` names each step once, and the lists hold only those names.
`NewRouter` panics when `Routes` or `BackgroundRoutes` is empty, since their
routes would be open.

### The time limit

- **Every route has the limit**, `httpkit.Timeout`, as its first step. It
  covers authentication, which has no limit of its own.
- **A handler that must outlive the limit clears it** with
  `httpkit.ClearTimeout(ctx)`, once the work the limit is for is done. If time
  has already run out, that returns an error, which the handler returns.
- **The stream's handler clears it after its last question, right before it
  starts the stream.** Opening one has a single limit, which ends before
  `APP_WRITE_TIMEOUT`, so a slow opening still gets its 500.
  `dispatch.Answering` keeps its own limit: the stream asks again when its
  session expires, long after.
- **The limit is a timer that cancels the context**, not
  `context.WithTimeout`: a deadline can't be taken back. The stream's context
  still ends when its client leaves.
- **`Timeout` tells a timeout from a client that left**, since both end the
  context with `context.Canceled`
  ([0050](0050-client-disconnects-are-not-errors.md)). When a handler fails
  with it because time ran out, `Timeout` returns an error that wraps
  `context.DeadlineExceeded` and not `context.Canceled`. Whichever ended the
  context first counts. Any other result passes unchanged.

### Only the user's activity extends a session

- **Authentication records nothing.** It resolves the session, and notes the
  use when one is due to be recorded. A request without a session passes.
- **Extending is a step of its own**, only in `Routes`, after a session is
  required. It records that use, and its failure fails the request.
- **The other routes leave the session's expiry alone.** The event stream only
  requires a session. Of the public routes, registration is refused with
  one, login replaces it, logout deletes it, and client error reports only
  log whose it is.

## Alternatives considered

- **One kind of middleware, given the error handler.** Each one that can fail
  repeats the argument, and a service would need the error handler to give a
  route its own body limit.
- **Route middleware everywhere.** Files, probes, 404s and 405s would go
  without, and the request log must be written after the error's response.
- **Each service passes its routes' whole list.** Services would have to know
  about authentication, and a forgotten argument would leave a route open.
- **A list without a timeout.** Whoever adds a route to it must remember a
  limit, and forgetting one shows only when a database hangs.
- **Another kind of route, for streams.** A fourth list for one route, whose
  opening would still need a limit.
- **A route opts out of extending.** Its own middleware runs after the lists,
  so the use would have to be recorded after the handler, where a failure can
  no longer change the response.

## Consequences

- `api.New` shows what each kind of route runs, but a step for every kind has
  to be added to all three lists.
- Forgetting `HandlePublicFunc` fails closed, with a 401. Forgetting
  `ClearTimeout` cuts the route off after the limit, which its first use
  shows.
- After `ClearTimeout`, whatever the handler waits on needs a limit of its own.
- Code behind `Timeout` can't tell a timeout from a client that left by the
  error, and the context reports no deadline. Nothing needs to today.
- `NewRouter` can't tell that a list lacks the step that requires a session.
  The tests that call every operation of the spec without one do.
- Tests cover the order of the steps, a stream that outlives the limit, a slow
  opening that gets its 500 within it, a background route that doesn't clear
  it and is cut off, and a client that leaves.
