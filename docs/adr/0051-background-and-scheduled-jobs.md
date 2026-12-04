# 0051. Background and scheduled jobs

- Status: Accepted
- Date: 2026-12-04
- Tags: back-end, architecture, database

## Context

Work is starting to happen outside requests. Expired sessions need deleting
every hour, and the roadmap adds much more: verification and reset emails,
AI evaluation of open answers, generated problems, imports and exports, and
study reminders at times users choose. Some of it runs on a schedule, and
some runs on demand, triggered by a request but too slow or too unreliable
to finish inside it.

The backend is a modular monolith whose services may be extracted later.
Services don't import each other, and each owns its tables. Running jobs is
infrastructure, not a business service, but it must keep those boundaries,
so that it can be extracted too.

Scheduled and on-demand jobs need the same machinery: storage, retries with
backoff, a limit on how many run at once, a history of runs, and recovery
after a restart. They differ only in what enqueues the job: a clock or
application code.

## Decision

- **One jobs subsystem serves both scheduled and on-demand jobs.** A
  schedule is one more way to enqueue a job.
- **A job is data: a name and a serializable payload.** Names are
  namespaced by their owning service (`identity.delete_expired_sessions`).
  Producers enqueue a name and a payload, never a function, so a job can
  cross a process boundary.
- **The owning service runs its jobs.** A service registers a handler for
  its job names, and the handler uses the service's own slice and store.
  The subsystem decides *when* a job runs, and the service decides *what* it
  does. The subsystem never reads or writes another service's tables, and no
  service reads or writes the subsystem's.
- **Services depend on the contract only.** `kit/jobs` holds the types and
  interfaces: jobs, handlers, registration, enqueueing, periodic schedules.
  The implementation lives in `internal/jobs`, and only `internal/app`
  wires it in. A depguard rule keeps services from importing
  `internal/jobs`, and keeps `internal/jobs` from importing any service.
- **Enqueuing takes the caller's transaction.** A job enqueued alongside a
  business change commits or rolls back with that change. In-process, this
  is an insert into the subsystem's table in the same transaction. After
  extraction, the same call writes to the service's own outbox, which a
  relay forwards. Callers don't change.
- **Delivery is at least once.** A job can run more than once (after a
  retry, or after a crash mid-run), so every handler is idempotent.
- **Schedules that users configure are domain data.** A study reminder
  belongs to the service that owns it, which stores it and enqueues a job
  for a set time. The subsystem stores only jobs and the periodic schedules
  that services declare in code.
- **It's built in stages, and built by us.**
  - *Now*, periodic jobs run in-process. A service declares a job's name,
    its interval and its handler, and `internal/jobs` runs it on a ticker
    for the server's lifetime, stopping before the database closes.
  - *At the first on-demand job*, `internal/jobs` gains a durable queue in
    PostgreSQL (`SELECT … FOR UPDATE SKIP LOCKED`), with payloads,
    retries and transactional enqueueing. A record of its own covers that
    design. Periodic jobs then run through the queue, and their
    declarations don't change.

## Alternatives considered

- **Separate services for scheduled and background work.** These would
  duplicate storage, retries and history for the same lifecycle.
- **A scheduler that calls HTTP endpoints.** This is the right model once
  services run as separate processes, and the contract above leads to it.
  Inside one process, it would turn internal operations into routes that
  need their own authentication and appear in the spec, just to call a
  function.
- **River** (a Go job queue in PostgreSQL). It's mature, and it offers the
  same model: kinds with JSON args, transactional enqueueing, periodic jobs.
  We build our own instead, as a deliberate learning and portfolio
  investment, and accept owning retries, locking and their edge cases. The
  contract stays close to River's, so switching later stays cheap.
- **Goroutines and tickers inside each service.** These are simple, but
  each service would own its lifecycle, retries and shutdown, and none of it
  would be extractable.
- **External schedulers** (`pg_cron`, Kubernetes CronJob). These put the
  schedule outside the application and its tests. They don't cover
  on-demand jobs, and there's no deployment yet.

## Consequences

- Job logic lives in each owning service's slices, tested like any other
  slice. The subsystem is tested once, with fake handlers.
- Every handler must be idempotent, and reviews check that. Nothing in the
  tooling can.
- Periodic jobs run on every instance until the durable queue exists. The
  first periodic job, deleting expired sessions, is idempotent, so that's
  harmless. A job that must run once per schedule waits for the queue.
- The durable queue is ours to build and maintain: locking, retries, backoff,
  cleanup of finished jobs, and visibility into failures.
- Extracting the subsystem means moving `internal/jobs` into its own binary
  and putting a client behind `kit/jobs`, plus an outbox per service for
  transactional enqueueing. The services' code stays the same.
