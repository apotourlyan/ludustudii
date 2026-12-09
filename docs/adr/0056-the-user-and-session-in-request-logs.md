# 0056. The user and session in request logs

- Status: Accepted
- Date: 2026-12-09
- Tags: back-end, observability, security

## Context

Every request has an ID, and one summary record is written after its response
([0026](0026-request-ids-and-request-logging.md)). Since sessions exist
([0047](0047-cookie-sessions-and-cross-site-request-protection.md)), most
requests act for a user through a session, but no log record says which.
"What failed for this user?" and "what did this session do?" can't be
answered from the logs, and client error reports, which come next, need the
same fields to be read next to the requests they describe.

The two answer different questions. The user is who the request acted for,
and stays meaningful for as long as the account exists. The session is one
login, in one browser: it tells a user's laptop from their phone, or a
stolen cookie from its owner. A session's row is deleted at logout and when
it expires ([0051](0051-background-and-scheduled-jobs.md)), so a session ID
in old logs no longer leads to its user unless the user is logged with it.

The request ID reaches every record through an attribute stored in the
context ([0019](0019-structured-logging-with-slog.md)): the middleware that
picks the ID derives a new context, and the logger adds the context's
attributes to each record. The user and session can't reach the summary the
same way. The summary is written by middleware outside the API, while the
session is resolved per route, inside it, on a context derived later
(`Authenticate`, which passes on a new request). The summary's context never
sees it.

## Decision

- **Request log attributes are a set that grows during the request.** The
  outermost middleware that already adds `request_id` creates the set in the
  request's context, with `request_id` in it. A step inside the request adds
  to the set instead of deriving a new context. Every record written with
  that request's context carries the set as it is when the record is
  written, the summary included, since it's written last.
- **Requests with a session log `user_id` and `session_id`:** the session's
  ID and the ID of the user it belongs to, always together. Authentication
  makes both available through `authn`, and the API wiring adds them right
  after it resolves the session, so `kit` and the services stay free of the
  logging package. A request without a valid session has neither attribute,
  never an empty one.
- **Only opaque IDs are logged.** Never the email or the session's token.
  The session's ID names it and the token authenticates it (0047), so
  logging the ID gives no one access.
- **It's the session the request carried, not one it created.** Login and
  registration start without a session, so their summaries have neither
  attribute. Logout carries one, so it has both.
- **`make logs-user ID=<user id>`** and **`make logs-session ID=<session
  id>`** print every record for that user or session, like `logs-request` does
  for one request.

## Alternatives considered

- **Only the user.** It answers most questions, but a user's logins look
  alike, so one stolen session can't be told from its owner's.
- **Only the session.** One attribute that leads to both, but only while
  the session's row exists: after logout or expiry, its records name no
  one.
- **Resolve the session before the request logger runs.** Then the
  summary's context would carry it with no new mechanism, but
  authentication would run on every request, static files and probes
  included: a database lookup for each.
- **Log the user in a separate record.** It breaks the
  one-summary-per-request rule of 0026, and finding a user's requests
  becomes a join on request IDs.
- **Only on records written after authentication** (a derived context, as
  today). The records from a failing handler would carry them, but not the
  summary, which is the record queried most.
- **The email.** Readable, but it's contact data in every record, and it
  changes. The ID is stable and leads to the email when it's needed.

## Consequences

- A user's or a session's requests and failures are one query away, and
  client error reports, the next decision, can be matched to them as well
  as by request ID.
- A later list of sessions or "log out everywhere" can show what each
  session did, and a security audit log can build on the same fields.
- The set is shared, mutable state per request, so adding to it is safe
  across goroutines. The idea isn't new: OpenTelemetry's HTTP instrumentation
  lets inner handlers add labels to the outer middleware's metric the same
  way (`otelhttp.Labeler`).
- User and session IDs are pseudonymous personal data. The logs stay on the
  machine for now; how long they're kept is decided with deployment.
- Login and registration summaries don't name the user or the new session.
  Recording sign-ins and failed attempts is a security audit log, a later
  decision.
- Tests cover the summary with and without a session, a handler's error
  record and a recovered panic's record, and a login and a logout.
