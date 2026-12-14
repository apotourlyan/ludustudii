# 0064. Query and mutation failures that aren't API errors are reported

- Status: Accepted
- Date: 2026-12-14
- Tags: front-end, back-end, observability
- Amends: [0057](0057-client-app-error-reports.md) (a query or mutation
  that fails with an error that isn't an API error is reported, as `query`
  or `mutation`)

## Context

[0057](0057-client-app-error-reports.md) reports failures that are bugs,
not conditions. From the query and mutation caches it reports only an
`ApiError`: a server error or a contract mismatch. A query or mutation can
also fail with anything its own code throws, such as a `TypeError` from a
bug in a `queryFn` or a `mutationFn`. That's a bug, and it's reported only
when it reaches a route's error page, as `route`: a suspense query's does.
A non-suspense query's, or a mutation's, shows a failure toast or an
inline error and is never reported.

Some failures that aren't `ApiError`s aren't bugs: a cancelled query
rejects with TanStack Query's `CancelledError`, and an aborted fetch with
an `AbortError`.

An error thrown in a query's `select` never reaches the query cache:
TanStack Query keeps it in the result of the observer that ran it. A
suspense query's still reaches the route's error page.

## Decision

- **A query or mutation that fails with an error that isn't an
  `ApiError` is reported**, by the caches, after its retries. The app
  retries only network failures and server errors, so such a failure has
  none.
- **Its kind says where it surfaced:** `query` for a query whose fetch
  failed, its `queryFn` included; `mutation` for a mutation whose
  `mutationFn` or callbacks threw. The report carries the error's message
  and stack, and no `failed_request`.
- **Cancellations and browser noise stay unreported:** a
  `CancelledError`, an error named `AbortError`, and what 0057 leaves out
  of uncaught errors, such as an error a browser extension raised.
- **A body lost on the way is a network failure.** openapi-fetch reads a
  response's body outside the try that turns a failed fetch into an
  `ApiError`, so the API client reads a copy of it first, and a
  `TypeError` while reading becomes a network `ApiError`: retried, and not
  reported, as [0031](0031-generated-api-types-and-typed-fetch-client.md) has
  every network failure be.
- **An error is reported once**, by the first that tells of it, by its
  identity. A suspense query's failure that the query cache reported isn't
  reported again from the route's error page, nor an unawaited
  `mutateAsync`'s rejection as unhandled, and one reason that goes
  unhandled twice, as a promise two callers await without handling, is
  reported once.
- **The endpoint accepts both kinds**, in the spec's enum and the server's
  validation.

## Alternatives considered

- **One kind for both, `request`.** Fewer values, but a mutation's
  failure is a change the user tried to make and a query's is a read, and
  the kind is what a reader of the log filters on.
- **Reporting `select` errors from the query's observers.** They'd be
  reported outside a suspense query too, but the cache tells of no
  observer's result, a `select` given inline runs again on each render
  and throws a new error each time, and no query of the app's runs one
  outside a suspense query.

## Consequences

- A bug in a query's or a mutation's code reaches the log wherever the
  page shows it, a toast and an inline error included.
- A suspense query's failure that isn't an `ApiError` is reported as
  `query`, not `route`; `route` is left to errors thrown while rendering,
  a `select`'s among them.
- A `select` outside a suspense query that throws isn't reported.
- Tests: the reporter's unit tests check each kind, that a cancellation
  and browser noise aren't reported and that an error is reported once;
  the API client's unit tests check that a body lost on the way is a
  network failure and an aborted one stays an abort; the hook's browser
  tests check a `queryFn` and a `mutationFn` that throw against the fake
  backend, and that a cancelled query isn't reported; the server's
  validation, handler and API tests accept each kind.
