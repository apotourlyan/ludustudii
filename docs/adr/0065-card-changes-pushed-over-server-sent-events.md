# 0065. Card changes pushed over server-sent events

- Status: Accepted, Amended by
  [0068](0068-registration-creates-an-account-and-no-session.md) (a
  registration deletes no session, so it ends no stream),
  [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)
  (a create and an update answer with the card, the later version of a card
  wins, a deletion marks the card's detail deleted instead of invalidating
  it, an event never makes an invalidated query fresh, and an event or an
  invalidation lets a fetch under way finish),
  [0079](0079-api-middleware-time-limit-and-session-use.md) (a background route
  runs a complete middleware list of its own),
  [0080](0080-card-changes-are-numbered-per-owner.md) (events carry their
  change's number; an opening stream sends the owner's latest number; what a
  client missed is asked for, not replayed from `Last-Event-ID`),
  [0081](0081-a-tab-applies-card-changes-in-order.md) (a tab applies events in
  the order of their numbers, and asks for what it missed instead of
  invalidating at every opening; a card goes where its ID puts it in a list; the
  names of the relay's channel and the stream's lock carry the user's ID),
  [0082](0082-the-error-trail-records-the-event-stream-and-each-session-change.md)
  (the error reporter also reads whether the stream is connected)
- Date: 2026-12-15
- Tags: back-end, front-end, api, architecture
- Amends: [0030](0030-server-state-owned-by-tanstack-query.md) (the
  stream's events write into the cache, and the stream sets the stale time
  and the refetch on focus of the queries it keeps current),
  [0054](0054-client-app-authentication.md) (a tab learns that its session
  ended from the stream too, not only from a request's 401) and
  [0060](archive/0060-middleware-before-routing-and-per-route.md) (background
  routes, which require a session without extending it)
- Work: #173, #187, #192, #202

## Context

The card list is an infinite query. A card mutation invalidates the lists,
and the list refetches every page it has loaded, as it does when it goes
stale or the window regains focus. A tab learns about a change another tab
or device made only on its next refetch.

A browser can keep an HTTP response open and read events from it as they
come (server-sent events, `text/event-stream`). `EventSource` sends the
page's cookies, reconnects on its own after a network failure, and sends the
ID of the last event it read in `Last-Event-ID`. It keeps no events: a
change sent while it was disconnected is lost unless the server replays it
(#174). It gives up for good on an answer that isn't a 200 event stream,
such as a 401, without telling the page which status it got.

Today's server doesn't suit a response that stays open:

- the server's write timeout ends any response still being written after
  it;
- `http.Server.Shutdown` waits for every connection to go idle, which an
  open stream never does;
- a request to a route that requires a session extends it
  ([0060](archive/0060-middleware-before-routing-and-per-route.md)), so a stream
  that reconnects would keep an untouched session alive;
- a stream outlives the session it was opened with: after a logout, and a
  login as someone else in the same browser, it would still carry the first
  user's changes;
- `testkit.Do` reads a whole body, and the spec is OpenAPI 3.0.3, which has
  no schema for the items of a stream.

Browsers limit a page to six HTTP/1.1 connections per origin, shared by
every tab, so a stream per tab would starve the tabs' other requests.

Services are packages of one binary that will be extracted, each with its
own database, and they don't import each other
([0001](0001-single-binary-services-as-packages.md)).

## Decision

### The stream

- **`GET /api/events` streams the user's changes**, as `text/event-stream`,
  from a service of its own, `events`, which owns the stream's format.
  It's at the top level, like identity's paths, since it carries every
  service's events.
- **It requires a session and doesn't extend it.** The route is registered
  as a background route (`HandleBackgroundFunc`), which runs the API's
  `Protected` middleware but not its `Active` middleware, so it requires a
  session without extending it. `ExtendSession` moves from `Protected` to
  `Active`, which runs only on the routes registered with `HandleFunc`,
  whose requests are the user's activity. The stream answers 401 without a
  session; the spec marks it `sessionCookie`. An open tab doesn't count as
  use, so the session's idle expiry stays meaningful.
- **Each event has an ID, a name and JSON data.** The ID is given by the
  events service as it encodes the event, and opaque to the client; the
  server ignores
  `Last-Event-ID` until #174 replays from it. The name starts with its
  source (`card.`, later `deck.`), and the data of each kind is a component
  schema in the spec. The stream sets a reconnection delay and asks
  proxies not to buffer it.
- **A heartbeat shows the stream is alive.** It's an event named
  `heartbeat`, without an ID, so `Last-Event-ID` still names the last
  change, whose data carries the interval it's sent at. It's the first
  message of every stream, before any event, each stream `EventSource`
  opens when it reconnects on its own included, and the stream sends it
  again whenever it has been silent for that interval, often enough that
  proxies don't drop it as idle. The interval is the server's alone: the
  client takes it from the heartbeat, so a change of the server's changes
  the client's watchdog too.
- **Events carry what changed**, so a tab applies one without a request:
  `card.created` and `card.updated` carry the card as its GET returns it,
  `card.deleted` its ID.

### Publishing

- **A broker in `kit/pubsub` fans out encoded events by user**, with no
  knowledge of any service. It's in memory, built and fed by the events
  service, which gives `internal/app` a way to close it at shutdown. Its
  buffer and limits are the stream's configuration, so the service that
  owns the stream builds it.
- **Services publish their events through the dispatcher**
  ([0066](0066-modules-talk-through-contracts-and-a-dispatcher.md)), after
  their store call returns, so only a committed change is published. The
  events service subscribes to them: it maps each one to the stream's own
  wire type, encodes it and feeds its broker, so it owns the stream's
  format, and a service that publishes knows nothing of the stream. A
  publish never fails the request: a lost event is recovered when the
  stream reconnects. The card stores return the card they wrote, and
  delete publishes only when it deleted a row. The card endpoints'
  responses don't change.
- **Publishing never blocks.** Each stream has a bounded buffer, and a
  stream whose buffer is full is closed, so a client that has stopped
  reading can't stall a card request. Its client reconnects.

### Holding a stream open

- **A write deadline per write replaces the server's.** The handler clears
  the server's deadline through `http.ResponseController`, then sets a
  deadline of the stream's own from now before each write, and flushes
  after it. The stream's write timeout is a constant of the events
  service, not the server's write timeout: it bounds how long one write
  may wait for the client to take it, which a live client never makes a
  small event do.
- **Shutdown ends every stream**: `internal/app` registers the events
  service's `Close`, which closes the broker, with
  `http.Server.RegisterOnShutdown`. `internal/app/server` knows no surface.
- **A stream ends with its session**, and says so first in a
  `session.ended` event, whose data is empty, when nothing took the
  session's place. Identity publishes `SessionDeleted` for every session it
  deletes, whatever the reason: a logout, a login or registration that
  replaced it, or the cleanup job's deletion of the expired ones. The
  events service subscribes to it: each stream of a session that ended
  gets `session.ended`, then closes. A replaced session's streams close
  without it: the browser that held the session holds its replacement, and
  its `EventSource` reconnects with it. The broker's subscriptions carry
  the session, so only that session's streams end. A stream closed for any
  other reason, the server shutting down or a full buffer, sends nothing,
  and its client reconnects.
- **A stream knows when its session expires.** It subscribes first, then
  asks identity whether its session is active, through the dispatcher, and
  ends with 401 when it isn't. The answer carries the session's
  `expires_at`, the earlier of its idle limit and its absolute end, and the
  stream sets a timer for it. When the timer fires, it asks again: a
  session used meanwhile has a later expiry, and the timer is set again for
  it; otherwise the session's streams end as a deleted session's do, with
  `session.ended`. The timer stops with the request, so nothing outlives
  it.
- **Streams are limited for the whole server and per user.** The server's
  limit is checked first: one stream over it gets 503 with an error code of
  its own, and one over the user's limit gets 429 with another. Neither
  sends `Retry-After`: a place frees when a stream ends, not after a
  period. A browser normally holds one.
- **The request log has one summary per stream**, written when it ends,
  with the stream's lifetime as its latency.

### The client app

- **One tab per browser holds the stream.** The tab that gets a Web Lock
  opens the `EventSource` and relays each event, each opening and closing
  of the stream, and the end of its session, to every tab over a
  `BroadcastChannel`. When it closes, another tab gets the lock. The lock
  and relay are generic, in `src/kit/`; the app shell starts them, in
  `src/app/`.
- **Each service binds its events to the stream in one place.** Its
  client, in `src/api/<service>/`, declares one binding: its queries' root
  key, its events' names, and the handler that writes them into the cache,
  next to its mutations
  ([0030](0030-server-state-owned-by-tanstack-query.md)). The stream knows
  no service: it listens to the names it's given. The app shell's stream
  process holds the list of bindings, and is the only code that knows
  whether the stream is connected.
- **Every tab writes each event into its cache**, through the binding of
  its name. Writes are idempotent and by ID: a created card goes at the top
  of every loaded list's first page unless it's there, an updated one
  replaces it where it appears and sets its detail, and a deleted one
  leaves the lists and invalidates its detail.
- **While the stream is connected, the queries under a binding's key**
  don't refetch on focus, and go stale only after 5 minutes. One that goes
  stale refetches only when it's read again, mounted or navigated back to,
  not while it stays on screen. While the stream isn't
  connected, the app's defaults apply. The process sets both as the query
  client's defaults for each binding's key, as functions that read whether
  the stream is connected, so the queries already on screen follow a
  change of status.
- **Mutations invalidate what they change, connected or not**, until they
  write the server's answer into the cache (#185). The tab that made the
  change gets its event too; the event and the refetch are both
  idempotent, so whichever comes second changes nothing.
- **Each opening of the stream invalidates every binding's key once**, the
  first included, since a change made before it opened never arrives.
  #174 replaces this with a replay.
- **The stream follows the user**
  ([0054](0054-client-app-authentication.md)): it opens once a user is
  logged in, closes on logout, and reopens on a change of user, whichever
  tab it happens in. `session.ended` is a fact about the stream, like its
  status: the leader closes its stream for good, so it doesn't reconnect
  into a 401, and relays it, and every tab, the leader included, leaves
  the session through the session watcher, as on its own 401, going to
  the login page saying the session ended. This path announces nothing on
  the session channel, which keeps carrying a user's logout and login in
  one tab. It isn't a binding's event, and nothing writes it into the
  cache. When `EventSource` gives up, which it does alike on a 401, a 429
  or a 503, the tabs work as if disconnected, and
  the leader opens a new one after a backoff: 30 s, doubling after each
  failure up to a few minutes, and back to 30 s once a stream opens. A
  stream refused at capacity or during an outage comes back on its own, and
  a 401 needs no handling of its own: the tabs' next request gets one too,
  and the session-end watcher logs out, which closes the stream.
- **A connection that died silently is reopened.** A connection dropped
  without an error, as when a laptop sleeps or a network changes, never
  fails. The leader treats no message, heartbeat or event, within two of the
  intervals the stream announced as a failure: it tells the tabs they're
  disconnected, closes the stream and opens a new one, as it does when the
  browser goes `online`. The watchdog starts with a stream's first
  heartbeat, which the leader relies on coming first, not with its opening.
  It runs in a hidden tab too, which the leader often is, while the user
  works in another. A page that becomes visible after being hidden longer
  than the interval reopens the stream at once, since a browser may run a
  hidden tab's timers late. Before the first heartbeat, neither applies. The
  heartbeat stays in the leader: it isn't a binding's event, the relay
  doesn't carry it, and nothing writes it into the cache.
- **Development and tests stream too**: the Vite proxy passes the stream
  through unbuffered, and `src/api/events/fake/` serves it with MSW, fed by
  the card fake's handlers.

### More instances and the service split

- **One instance only, for now**: a change reaches only the streams on the
  instance that made it.
- **More instances, or the split, go through a message bus.** Each service
  writes its events to an outbox in its own database, in the transaction
  that made the change; a relay publishes them to the bus, and the service
  holding the streams subscribes and feeds its broker. The client keeps one
  stream however many services there are. The bus gets its own record.
- **A change log for replay (#174) is per service**, in its own database,
  so one stream needs a position in each service's log, or a bus that
  keeps an ordered log. #174 decides which.

## Alternatives considered

- **Polling, or refetching on a timer.** Every tab refetches every loaded
  page on each tick, changed or not, and still lags by up to a tick.
- **WebSockets.** Messages only go one way here, and a WebSocket gets no
  automatic reconnection, `Last-Event-ID` or plain HTTP semantics.
- **A stream per tab**, or a `SharedWorker` holding one. Each tab would hold
  one of six connections; a `SharedWorker` isn't available everywhere,
  Chrome on Android among them.
- **Events carrying only IDs.** Every tab would fetch every changed card,
  and once services are split, the service holding the streams can't read
  another service's rows.
- **Mutation responses carrying the card.** The tab that made the change
  gets its event anyway; if the wait for it ever shows, optimistic updates
  cover it, without changing two endpoints' contract.
- **Postgres LISTEN/NOTIFY between instances.** It reaches only connections
  to the same database, and each service will have its own.
- **A stream per service.** Simpler replay, but a stream per service in
  each browser, and each service repeating the work of long connections.
- **A heartbeat comment.** `EventSource` never shows a comment to the
  page, which then can't tell a quiet stream from a dead one.
- **A copy of the heartbeat interval in the client.** The two would drift
  apart, and a client watching for a shorter interval than the server's
  would reopen streams that are alive.
- **A fixed lifetime per stream.** Each reconnection refetches the lists
  until #174, and a session's expiry would still go unnoticed until then.
- **Letting the stream extend the session.** An idle session would never
  expire while a tab is open.
- **The leader leaving on `session.ended` and announcing the logout** on
  the session channel, for the other tabs to follow. The channel would
  carry the server's findings too, not only a user's logout and login in
  one tab.
- **`session.ended` for a replaced session too.** The leader would take it
  for the end of the browser's session, and leave the session that
  replaced it, as right after a renewal.
- **A timer in the client, from the session's `expires_at`.** Each use
  moves the idle expiry, which only the server sees
  ([0054](0054-client-app-authentication.md)).

## Consequences

- Card changes appear in every tab and device within moments, and the lists
  refetch when the stream opens, after the tab's own changes, and otherwise
  only when one is shown more than 5 minutes after its last fetch.
- The tab that made a change shows it once its event or its refetch
  arrives, a moment after the response. Optimistic updates are a follow-up
  (#185).
- A fetch under way when an event lands and changes its query's data
  would write over the event: a refetch that read the server before the
  change, and `fetchNextPage`, which builds its pages from the data it
  started with. Once that fetch ends, the query is marked stale: on screen
  it refetches then, and otherwise when it's next read.
- A tab leaves a session the server ended without waiting for a request.
- A stream that died silently is reopened within two heartbeat intervals,
  50 seconds by default, or later in a hidden tab whose timers the browser
  delays.
- A new service that publishes adds its events to its contract and its
  stream events to the spec, the events service subscribes to its events
  and maps them to the stream events, and the client declares the
  service's binding in its client folder and adds it to the stream
  process's list of bindings; the stream, the broker and the relay don't
  change.
- More than one instance needs the bus first.
- The API tests need a stream helper next to `testkit.Do`, which checks the
  status and headers against the spec, validates each event's data against
  its component schema, and cancels once it has what it needs.
- Enforced by those tests, the spec and this record; nothing checks that a
  service publishes only after its store call returns.
