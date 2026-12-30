# 0077. One time limit for work that uses the database

- Status: Accepted, Amended by
  [0079](0079-api-middleware-time-limit-and-session-use.md) (the event stream's
  request has the limit until the stream starts, in place of a limit on its
  login check and a write deadline of its own; a request's limit is a timer,
  not a context deadline)
- Date: 2026-12-29
- Tags: back-end, database, configuration, operations
- Amends: [0066](0066-modules-talk-through-contracts-and-a-dispatcher.md) (an
  answerer's context is the asker's with a limit, no longer the asker's as it
  is)

## Context

`DB_STATEMENT_TIMEOUT` is enforced by the database. When its process hangs,
or the network drops its packets, no answer comes back, not even the
timeout's error, and nothing on the server's side gives up. Each stuck query
holds a connection of the pool, and once all are held, every request waits
for one without a limit.

`APP_WRITE_TIMEOUT` doesn't help: it limits writing the response and never
cancels the handler. Nor does TCP keepalive, which a hung process's host
still answers.

## Decision

- **One limit covers all work that uses the database**, the wait for a free
  connection included: `APP_OPERATION_TIMEOUT`, 8 seconds by default, set as
  a context deadline where the work starts.
- **The default is 8 seconds because the limit is a total.** One statement can
  take 5 seconds, its own limit by default, and the work may also wait for a
  connection, run other statements and hash a password. With less room for
  those, the server would often give up first and lose the database's own
  error. Of `APP_WRITE_TIMEOUT`'s 10 seconds, 2 are left to write the 500.
- **The server refuses to start** unless `DB_STATEMENT_TIMEOUT` <
  `APP_OPERATION_TIMEOUT` < `APP_WRITE_TIMEOUT`. A statement timeout of 0 is
  left out of the comparison. The order lets a database that still answers
  report its own error first, and leaves time to write the 500.
- **A request has the limit in total**, authentication included, on every
  API route but the event stream's. Past it, the answer is the 500 that
  [0050](0050-client-disconnects-are-not-errors.md) gives a server-side
  timeout.
- **A job's run has the limit.** The jobs runner gets it in its
  configuration.
- **The event stream has no deadline, but its session lookups do:** the login
  check before the stream's handler, and the question whether the session is
  still active. Identity sets both limits where it registers the work, not in
  the handlers. `dispatch.Answering` takes the limit of each answer, and
  `httpkit.BeforeWithin` limits authentication alone: the request it passes on
  doesn't carry the limit, so it never reaches the context the stream runs
  on. The two limits together can outlast `APP_WRITE_TIMEOUT`, which counts
  from the start of the request. So once the question returns, and before any
  answer, the stream's handler gives the response the stream's own write
  timeout from then. Without it, a failed question's 500 or an inactive
  session's 401 could be lost.
- **Opening a connection has the limit in total.** `rdb.Config` gets a
  connect timeout, which `app.Run` sets to `APP_OPERATION_TIMEOUT`. Zero sets
  none.

### Opening a connection

When work is still waiting for a connection as one is discarded,
`database/sql` opens the next one itself, without the work's deadline, and
pgx has no connect timeout by default. We reproduced it with a pool of one
connection and a database that went silent while one query ran and others
waited. All stopped on time, but the new connection kept the only place, so
every query still timed out after the database was back. With the limit, the
pool recovered.

`rdb` wraps pgx's `driver.Connector` in one that calls its `Connect` with a
context that ends after the limit. So the limit is a total: the name's
lookup, every address, and TLS and then without. It ends with `Connect` and
doesn't touch the open connection. A `connect_timeout` in the connection
string isn't overridden: a shorter one still applies to each attempt.

### When time runs out

pgx stops waiting for the answer, closes the connection and returns
`context.DeadlineExceeded`, and the connection's place in the pool is free
for others. `database/sql` learns that it's closed only when it next takes
it, and then discards it and opens another. In the background, pgx asks the
database to cancel the statement and closes the socket, within 15 seconds.
Work that was still waiting for a connection just stops waiting.

### Testing it

A TCP proxy in front of the test database stands in for one that accepts a
query and never answers. It forwards until the test silences it; then it
still accepts connections and reads, but sends nothing back. `pg_sleep`
can't stand in: that database still answers a cancellation. The test closes
the proxy's connections when it ends, or pgx's background close fails the
goroutine leak check.

### Not covered

- **How long one service may keep another waiting**, by a question or an
  event. No subscriber uses the database today. That's decided when the
  services are separated.
- **Migrations**, which run outside the server, through goose or
  `migratedb`, and have no limit.
- **The two pings**, which have their own: 5 seconds at the start, and 1
  second for readiness.

## Alternatives considered

- **A longer limit for jobs.** The only job is one statement, which the
  database already cancels after 5 seconds, so a longer run would gain
  nothing. A job that outgrows the limit does one batch per run, and leaves
  the rest to its next runs.
- **Each handler limits its own lookup.** A handler that forgets would wait
  forever, and nothing would show it. `dispatch.Answering` can't be called
  without a limit.
- **pgx's own connect timeout** for new connections. It counts per address,
  not in total, and leaves out the name's lookup.

## Consequences

- A hung database costs a request about 8 seconds and a 500, instead of a
  wait without end.
- A change can be stored although its request got a 500, when only the answer
  was lost. Its event isn't published then.
- A login or registration counts its wait for a password hash in the limit.
- For up to 15 seconds after a timeout, the server can hold more sockets to
  the database than `DB_MAX_OPEN_CONNS`.
- Once the database is back, queries can still fail until a connection that
  was being opened times out.
- Tests with the silent proxy cover a request, a job's run and both session
  lookups. `rdb`'s keeps the reproduction: one connection, a database that
  goes silent and comes back, and a query that works again. `env`'s tests
  cover the order of the timeouts.
