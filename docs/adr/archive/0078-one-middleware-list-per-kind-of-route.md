# 0078. One middleware list per kind of route

- Status: Superseded by
  [0079](../0079-api-middleware-time-limit-and-session-use.md)
- Date: 2026-12-29
- Tags: back-end, architecture, api
- Amends: [0060](0060-middleware-before-routing-and-per-route.md) and
  [0065](../0065-card-changes-pushed-over-server-sent-events.md) (the API takes
  one complete list of route middleware per kind of route, instead of
  `Route`, `Protected` and `Active`)

## Context

The API has three kinds of route, by how a service registers them:
`HandleFunc`, `HandleBackgroundFunc` and `HandlePublicFunc`. What each kind
runs had to be put together from three fields of `httpkit.APIConfig`:
`Route`, `Protected` and `Active`. The order of the steps wasn't visible where
the API is built. The request's limit
([0077](../0077-one-time-limit-for-work-that-uses-the-database.md)) would have
added a fourth field, whose routes only a comment would name.

## Decision

`APIConfig` has one list per kind of route. Each is complete and in order,
and the route's own middleware follows it:

| List | Registered with | Steps |
| --- | --- | --- |
| `Routes` | `HandleFunc` | timeout, authenticate, log the session, require a session, extend it |
| `BackgroundRoutes` | `HandleBackgroundFunc` | authenticate, log the session, require a session |
| `PublicRoutes` | `HandlePublicFunc` | timeout, authenticate, log the session |

- **`api.New` names each step once**, in a variable, and the lists hold only
  those names.
- **The timeout is a step like the others**, `httpkit.Timeout(limit)`, which
  panics when the limit isn't positive.
- **`NewAPI` panics when `Routes` or `BackgroundRoutes` is empty**, since
  their routes would be open. `PublicRoutes` may be empty.

What each kind of route does stays as 0060, 0065 and
[0077](../0077-one-time-limit-for-work-that-uses-the-database.md) decided.

## Alternatives considered

- **Each service passes the whole list when it registers a route.** Services
  would have to know about authentication, and a forgotten argument would
  leave a route open.

## Consequences

- `api.New` shows exactly what each kind of route runs.
- A step that every kind runs is written in each list, so a new one has to be
  added to all three.
- `NewAPI` can't tell that a list lacks `authn.Require`. The tests that call
  every operation of the spec without a session do.
