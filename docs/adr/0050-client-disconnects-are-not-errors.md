# 0050. Client disconnects are not errors

- Status: Accepted
- Date: 2026-12-01
- Tags: back-end, observability

## Context

[0006](0006-central-error-handling.md) logs every unexpected error at error
level and answers it with a 500. When a client disconnects, net/http cancels
the request's context, and any step waiting on it fails with
`context.Canceled`. That is a client leaving, not a server failure, but it
was logged as one, and the request log recorded a 500 the client never
received.

## Decision

- A `context.Canceled` while the request's own context is done means the
  client went away. The central handler logs it at debug and writes no
  response.
- A cancellation while the request's context is still live (our own code)
  and a server-side timeout (`context.DeadlineExceeded`) stay unexpected:
  error level and a 500.
- The request log records such a request with status 499, the conventional
  "client closed request" (nginx), at info level. 499 is never sent; it only
  keeps the log from showing a success or a failure that didn't happen.

This amends 0006's "anything else is unexpected" and
[0026](0026-request-ids-and-request-logging.md)'s "warning for 4xx".

## Alternatives considered

- **Keep logging it as an error.** Normal client behavior fills the error
  log, hides real failures and would trip alerting on errors.
- **Log the implicit 200.** True to what net/http records, but reads as a
  success.
- **Warn level for 499**, like other 4xx. A client leaving isn't a client
  error.

## Consequences

- Clients giving up no longer produce error records; they show as a 499
  request summary at info and a debug record from the central handler.
- 499 exists only in the request log. It never reaches a client and isn't
  part of the OpenAPI spec.
- Cancellations by our own code and server-side timeouts still surface as
  errors, so real faults aren't hidden.
- Enforced by the router and request logger unit tests.
