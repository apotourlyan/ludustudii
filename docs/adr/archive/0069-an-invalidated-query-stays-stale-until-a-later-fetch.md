# 0069. An invalidated query stays stale until a later fetch

- Status: Superseded by
  [0072](../0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)
- Date: 2026-12-26
- Tags: front-end, architecture
- Amends: [0065](../0065-card-changes-pushed-over-server-sent-events.md) (an
  event never makes an invalidated query fresh, and the stream's opening, a
  deletion's event and a mutation's 404 let a fetch under way finish)

## Context

An invalidation says that a query's data may be older than the server's. The
stream's opening, a deletion's event and the mutations all invalidate
([0065](../0065-card-changes-pushed-over-server-sent-events.md)). TanStack Query
loses or misapplies that mark in three ways:

- **A write clears it.** Writing an event into a query counts as fetching it.
  When the refetch after the stream reopens fails and an event follows, the
  query passes for fresh, and the changes missed while the stream was down
  stay missing.
- **Invalidating cancels a fetch under way** for a query on screen that has
  data, and starts another. A page's load that waits for the first fetch
  fails with it. Opening a card's edit page while the card is being
  refetched, just as the stream opens again, shows the error page, though no
  request failed.
- **A cancelled fetch drops it.** When a query's last watcher leaves, its
  fetch is cancelled and the state from before the fetch comes back, without
  a mark made since.

## Decision

- **An event never makes an invalidated query fresh.** It says what one card
  is now, not that the rest is current. A query that was invalidated before
  the event's write is marked again after it. Marking sends no request: the
  query's next read asks the server.
- **An invalidation for what the tab is told lets a fetch under way finish**:
  the stream's opening, an event, or a 404 that says a card is gone. That
  fetch may have read the server before the change, so its query is
  invalidated again once it has ended: on screen it refetches then, and
  otherwise when it's next read. Several invalidations during one fetch share
  the refetch that follows it.
- **An invalidation for the tab's own change cancels it and fetches again**,
  once the server has confirmed the change: a create, an update or a delete
  that succeeded. The answer under way may be from before the change, and
  showing it would undo what the user just did, or hold up the page that
  opens after a save. Only a query on screen that has data is fetched again;
  the fetch of any other finishes, and its query is invalidated after it, as
  above.
- **The mark survives however a fetch ends**: with data, with an error or
  cancelled. After an error or a cancellation, only the mark is made, without
  a request, so a failing server isn't asked again at once.
- **An event written into a query during a fetch marks it in the same way**,
  even when the write leaves the data equal, since that write clears the mark
  too.
- **A paused fetch counts as under way**: a retry waits while the tab is
  hidden, and goes on once it shows again.
- **Every invalidation goes through one helper**, `invalidateKey` in
  `src/api/invalidate.ts`, which every service's events and mutations and the
  stream's process can import. Lint forbids `invalidateQueries` elsewhere.

Clearing the cache when the user changes
([0067](../0067-the-tabs-session-owned-by-a-client-outside-react.md)) isn't an
invalidation: it still cancels what's under way, whose answer is the last
user's.

## Alternatives considered

- **Refetching an invalidated query on each event.** A failing server would
  get a request per event.
- **Not writing events into an invalidated query.** After a failed refetch, a
  list on screen would stop following the stream.
- **A page's load that asks again when its request is cancelled.** Every new
  page would have to remember it, and a load cancelled twice would still
  fail.
- **Passing `cancelRefetch: false` at each call.** It keeps the fetch, but
  not the mark once that fetch ends, and a call that forgets it looks the
  same as one that doesn't need it.

## Consequences

- A refetch that fails after the stream reopens no longer hides the changes
  missed meanwhile once an event arrives: the next read asks again.
- An invalidation for what the tab is told, during a fetch, costs one more
  request after it, rather than a cancelled one and a new one. The page may
  show the first answer for a moment before the second replaces it.
- When a fetch under way fails after an invalidation, a query on screen isn't
  asked for again, so a page can stay outdated until it's next read, such as
  the page of a card deleted meanwhile. In return, a failing server gets no
  extra requests.
- A page's load that waits for a fetch the tab's own change cancels fails with
  it and shows the error page, such as when "Learning cards" is clicked during
  the list's refetch and a card is then deleted. "Try again" recovers: it
  loads the list again. A save doesn't show it, since the card's page opens
  after it. It lasts until #185, when a successful mutation invalidates
  nothing.
- A list left on screen after a failed refetch stays incomplete until
  something reads it again, though it goes on following events.
- Lint enforces the helper. Unit tests of the helper and of the stream's
  events cover each way a fetch can end, and browser tests cover a page's
  load while the stream opens again, and a save and a delete while an older
  request is under way.
