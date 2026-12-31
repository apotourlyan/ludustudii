# 0057. Client app error reports

- Status: Accepted, Amended by
  [0062](0062-errors-the-client-app-throws-carry-no-user-input.md) (an
  error's message and stack are sent as thrown),
  [0063](0063-error-reports-wait-out-a-rate-limit.md) (a send refused with
  `Retry-After` is sent again after the wait, and a change of user drops
  what can't be sent at once),
  [0064](0064-query-and-mutation-failures-that-arent-api-errors-are-reported.md)
  (a query or mutation that fails with an error that isn't an API error is
  reported, as `query` or `mutation`),
  [0075](0075-one-client-owns-the-tabs-session.md) (the reporter starts
  over after the same user's login in another tab too, though the cache
  stays),
  [0079](0079-api-middleware-time-limit-and-session-use.md) (reports don't
  extend the session),
  [0082](0082-the-error-trail-records-the-event-stream-and-each-session-change.md)
  (the trail also carries what happens to the event stream, and names each
  change of session that empties it; a report says whether the stream was
  connected)
- Date: 2026-12-09
- Tags: front-end, back-end, observability, security
- Amends: [0047](0047-cookie-sessions-and-cross-site-request-protection.md)
  (a fourth route open without a session)

## Context

The server logs every request, and its failures, with the request's ID, user
and session ([0026](0026-request-ids-and-request-logging.md),
[0056](0056-the-user-and-session-in-request-logs.md)). The client app's
failures happen in users' browsers and reach no one: a page that crashes
while rendering, a promise nobody awaited, a server error a user saw as a
toast. They show only in a developer's console, and only if the developer is
the one who hit them.

An error alone is rarely enough to fix it. What the user did just before
(where they navigated, which requests failed) is what makes it reproducible,
and that context must not carry what they typed.

Hosted error trackers (Sentry and the like) and OpenTelemetry's browser SDK
solve this, at the cost of a third party holding user data, or of a
collector and a tracing backend that nothing else needs yet. The server
already has a structured log that every other failure goes to.

Reports arrive from browsers, so anyone can send them, logged in or not, and
each report becomes log records. An endpoint that writes logs is a way to
flood them.

## Decision

### What's reported

- **Failures that are bugs, not conditions.** The client reports:
  - an uncaught error, and a rejected promise nobody handled;
  - an error a route shows on its error page, unless it's an API failure,
    which is reported where it happened;
  - a server error (5xx) that a query or mutation ends with, after its
    retries;
  - a contract mismatch: a response that means the client and the API
    disagree, such as a binding error, an unsupported method or media type,
    or an error body that isn't the API's shape.
- **Not reported:** network failures, a 401 (a session ending, which 0054
  handles), and the failures the app expects and shows, such as validation
  errors, a missing card or a rate limit. They're the user's situation, not
  a defect.

### What a report carries

- **The error:** its kind, message and stack, when it occurred, the route
  pattern it occurred on, and the status, code and request ID of the failed
  response when there is one, which leads to the server's records for it.
- **The app load:** `app_load_id`, a random ID made when the app starts and
  kept only in memory, so a reload makes a new one, and the app's version.
  It groups the reports of one load, whose trail they share.
- **A trail of what happened before**, at most the last 30 entries:
  navigations (the route pattern and its params), API responses (the
  method, the path template, the status and the request ID), notifications
  shown, and the session ending or changing. Params go by the names the
  router's types give them: a splat's value as `_splat`, without the
  untyped `*` copy TanStack Router also sets, which isn't a param name.
- **Never what the user entered or searched for.** No form values, no
  mutation variables, no URL search strings, no request bodies, and no
  clicks or keystrokes. Paths are templates (`/api/library/cards/{id}`); a
  route's params are IDs.
- **Never the user or the session.** The server adds them from the
  request's session (0056), so a report can't claim to be from someone else.

### The endpoint

- **`POST /api/client-errors` takes a batch of 1 to 10 reports and answers
  202.** It's public, since failures happen while logged out too, on the
  login page or when the current user query fails. Its body is limited to
  64 KiB, and each field has a maximum length in the spec.
- **Each report becomes one log record** at error level, its fields under
  a `client` group. The record carries the report request's own ID, and its
  user and session when it has one (0056). Nothing is stored in the
  database.
- **Three limits, checked in order:**
  - **per user**, for a request with a session;
  - **per client network** (the IP, an IPv6 address by its /64, as
    [0052](0052-rate-limits-key-ipv6-clients-by-64-network.md) decided),
    for a request without one;
  - **for the whole server**, a backstop for many clients at once. It logs
    one warning when it starts refusing, and another with the count of
    refused requests when it allows again, not one per refusal. The second
    comes with the next request allowed, however late, rather than from a
    timer.

  A request over a limit gets 429 `too_many_requests`, and its reports are
  dropped.

### The client

- **One reporter in `src/app/telemetry/`**, started with the app. It
  collects from the places that already see each failure: window events for
  uncaught errors and rejections, the route error page, and the query and
  mutation caches, as the session watcher does (0054). The trail comes from
  the router's navigations and from listeners that the API client and
  notifications offer, so `src/api/` and `src/shared/` never import the
  reporter.
- **It batches, dedupes and caps.** Reports queue and are sent together a
  few seconds after the first, at 10, and when the page is hidden. A
  repeat of a queued report (same kind, message and route) increases its
  count. At most 50 reports are sent per app load.
- **It fits each report to the limits** before queuing it. It cuts every
  string to its limit, keeping the start, counted in code points as the
  server counts runes, and ending in "…" when cut. It keeps the last 30
  trail entries and at most 10 params each, and stops a report's count at
  its maximum. The server refuses a whole batch for one field over a
  limit, so nothing the reporter sends may exceed one.
- **It keeps each request within 64 KiB,** the server's body limit and the
  most `fetch` lets `keepalive` requests carry at once. Fitting the fields
  isn't enough: 10 reports, or one report's 30 trail entries, can each be
  within their limits and together exceed it. It measures a batch's
  encoded JSON before sending and sends fewer reports when it's over,
  leaving the rest for the next batch. A report too large alone loses its
  oldest trail entries, then the end of its stack, until it fits. The
  server refuses a body over 64 KiB whole, with 413.
- **It sends with `fetch` and `keepalive`**, which delivers a batch even
  when the page is closing, carries the session cookie, and sends JSON.
  It's a plain request, not a mutation, so it never shows in the caches it
  watches, and its own failures are dropped, never reported.
- **It never throws.** Reporting a failure must not cause one.
- **A change of user starts over.** Where the app clears its cache for a
  new user (0054), the reporter sends what's queued and empties its trail,
  so one user's routes never appear in another's report. Reports sent after
  a logout carry no user.

## Alternatives considered

- **A hosted error tracker.** Source maps, grouping and alerts out of the
  box, but a third party receives users' errors and trails, and a
  portfolio project shows less of how it works.
- **OpenTelemetry's browser SDK now.** The standard, and the likely
  destination, but it needs a collector and a backend for traces, for one
  kind of signal. The report's fields follow OpenTelemetry's names for
  exceptions where they exist, so moving is a mapping.
- **Reports only from logged-in users.** Simpler limits and no anonymous
  writes to the logs, but failures on the login page, or of the current
  user query itself, would never arrive.
- **One limit per IP for everyone.** Users behind one network address,
  such as an office or a mobile carrier, would share a budget, and one
  failing tab would silence the others.
- **A table of reports.** Queryable and kept, but a schema and retention
  for data the log already holds, with the same tools as server errors.
- **`navigator.sendBeacon`.** Made for this, but it can't set headers, and
  browsers have differed on sending JSON with it. The API requires
  `application/json` ([0009](0009-strict-json-request-binding.md)).
- **Click and input breadcrumbs.** More context, but they're where typed
  data leaks into a trail, and navigations and requests usually suffice.
- **The full URL in the trail.** Exact, but search strings hold what users
  type and where they were going, such as login's `redirect`.
- **The server cutting long values.** Nothing would be lost to a long
  stack, but the server would no longer log reports as sent, and
  validation would accept what it should refuse.
- **Field limits low enough that 10 full reports fit in 64 KiB.** No
  measuring, but about 6 KiB a report, stack and trail included, which a
  single minified stack can take.
- **Accepting the valid reports of a batch.** One field over a limit would
  lose one report instead of the batch, but at the cost of a
  partial-success response, for a case that is then only a reporter bug.

## Consequences

- A client failure is a log record next to the server's, found with
  `make logs-errors`, `logs-user` and `logs-session`, and joined to the
  request that failed by its request ID.
- Stacks are minified in production builds until source maps are handled,
  which is decided with deployment.
- Anyone can write a bounded amount to the logs. The limits bound how much;
  their values are configuration, tuned with real traffic.
- Reports carry the session cookie, which names their user and session in
  the log, but they don't extend an idle session: only routes that require
  a session do ([0079](0079-api-middleware-time-limit-and-session-use.md)).
- The client's `src/api/` and `src/shared/` gain small listener hooks, so
  the app shell can observe them without lower layers knowing about it.
- Failures in the reporter itself are invisible by design.
- Tests: the endpoint's limits, validation and records on the backend; the
  reporter's batching, dedupe, cap and trail in unit tests; a reported
  failure end to end against the fake, with its trail and without what the
  user typed.
