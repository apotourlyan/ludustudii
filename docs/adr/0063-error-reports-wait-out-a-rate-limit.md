# 0063. Error reports wait out a rate limit

- Status: Accepted
- Date: 2026-12-14
- Tags: front-end, observability
- Amends: [0057](0057-client-app-error-reports.md) (a send refused with
  `Retry-After` is sent again after the wait)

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
- Neither is reported, and the reporter still never throws.

## Alternatives considered

- **Dropping a refused batch, as 0057 did.** Simplest, but it loses valid
  reports in the bursts the limits exist for.
- **Retrying every failure with a backoff.** A network failure while
  offline, or a 400 from a reporter bug, would be retried for nothing, and
  the backoff would guess at a wait the server already states.
- **Sending when the page is hidden, wait or not.** The last chance before
  the page may close, but the server would refuse it, and the request
  would only add to the traffic the limit is holding back.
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
- Unit tests with fake timers check that a 429 with `Retry-After` holds
  sending until the wait has passed and then sends the batch and what
  queued meanwhile, and that every other failure is dropped.
