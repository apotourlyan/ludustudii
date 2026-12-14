# 0063. Error reports wait out a rate limit

- Status: Accepted
- Date: 2026-12-14
- Tags: front-end, observability
- Amends: [0057](0057-client-app-error-reports.md) (a send refused with
  `Retry-After` is sent again after the wait, and a change of user drops
  what can't be sent at once)

## Context

[0057](0057-client-app-error-reports.md) has the reporter drop a failed
send: its own failures are never reported, and nothing is retried. The
server limits `POST /api/client-errors` per user, per client network and
for the whole server, and refuses a request over a limit with 429
`too_many_requests` and a `Retry-After` that says when it will allow again.

A batch refused that way was valid. Dropping it loses reports only because
they came too soon, often during a burst of failures, which is when they
matter most. Sending the next batch before the wait has passed is refused
too, and loses that batch as well.

0057 also has the reporter send what's queued when the user changes, so
one user's reports go before the next user's session. The server names
the user from the request's cookie, which by then is the next user's or
nobody's. A report waiting for the wait to pass, or for a send in flight
to settle, would be sent after the change, and logged as the next user's,
with the last user's trail.

## Decision

- **A send that fails with an `ApiError` carrying `Retry-After` goes back
  to the front of the queue.** Its reports counted toward the 50 per app
  load when they were queued, so they don't count again. A repeat of one,
  queued while the batch was out, adds its count to it, so each failure
  still waits once.
- **Nothing is sent until the wait has passed**, through the reporter's
  injected timer: not when a batch's timer fires, not at a batch's worth,
  and not when the page is hidden. Reports queued meanwhile wait too,
  within the cap. When the wait ends, the batch goes with what came,
  as many requests as it takes, one at a time.
- **Any other failed send is still dropped**: a 429 without
  `Retry-After`, a server error, a network failure, or a 400, which only a
  reporter bug causes.
- **A change of user sends what can go at once and drops the rest.**
  With no send in flight and no wait, one request's worth is sent;
  everything else queued is dropped. A send in flight when the user
  changes isn't put back if it's refused, though its wait still holds.
  Dropped reports counted toward the 50 when they were queued, and still
  do. Nothing queued before a change of user is sent after it.
- Neither a failed send nor a dropped report is reported, and the
  reporter still never throws.

## Alternatives considered

- **Dropping a refused batch, as 0057 did.** Simplest, but it loses valid
  reports in the bursts the limits exist for.
- **Retrying every failure with a backoff.** A network failure while
  offline, or a 400 from a reporter bug, would be retried for nothing, and
  the backoff would guess at a wait the server already states.
- **Sending when the page is hidden, wait or not.** The last chance before
  the page may close, but the server would refuse it, and the request
  would only add to the traffic the limit is holding back.
- **Sending what waits after a change of user anyway.** No report would
  be lost, but the request would carry the next user's cookie, so the
  server would log one user's failures and trail as another's.
- **Keeping waiting reports in storage across loads.** Nothing would be
  lost to a closed page, but a report belongs to its app load, and storage
  would keep its trail after the user leaves.

## Consequences

- A report sent after a wait arrives late; its `occurred_at` still says
  when the failure happened.
- A page closed during a wait loses what's queued, as a page closed
  before a batch's timer always has.
- The wait is as long as the limit's period allows, which the server's
  configuration bounds.
- Reports that can't go at once when the user changes are lost, as when
  the page closes, so a burst of failures followed by a logout may lose
  some.
- Unit tests with fake timers check that a 429 with `Retry-After` holds
  sending until the wait has passed and then sends the batch and what
  queued meanwhile, that every other failure is dropped, and that a change
  of user during a wait or a send in flight drops what can't go at once.
