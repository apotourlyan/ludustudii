# 0072. Changes are written into the cache, and a fetch under way finishes

- Status: Accepted
- Date: 2026-12-27
- Tags: front-end, back-end, api, architecture
- Supersedes:
  [0069](archive/0069-an-invalidated-query-stays-stale-until-a-later-fetch.md)
- Amends: [0030](0030-server-state-owned-by-tanstack-query.md) (a card
  mutation that succeeds writes the cache instead of invalidating it, and
  asks identity's client whether the user is still the same one) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (a create and
  an update answer with the card, the later version of a card wins, an event
  never makes an invalidated query fresh, and an event or an invalidation
  lets a fetch under way finish)

## Context

The cache learns of a change from the server's answer to this tab's own
request, from an event of the stream, or from a fetch. TanStack Query lets
them undo each other:

- A fetch under way stores what the server had when it read, or, for
  `fetchNextPage`, the pages from when it started, over any write made
  meanwhile.
- A write counts as a fetch: it clears the mark of an invalidated query,
  though it says what one card is now, not that the rest is current.
- Invalidating a query on screen cancels its fetch. A page's load that waits
  for that fetch fails, and shows the error page.
- A cancelled fetch restores the state from before it, without a mark made
  since.

An answer and an event about one card also arrive in either order, and a
request goes on after a logout, which clears the cache.

## Decision

### Writing a change

- **A create and an update answer with the card**, as its GET returns it.
- **The forms and the delete dialog wait for the answer. A mutation that
  succeeds then writes it**, through the functions that write events:
  - a created or updated card goes into the lists and into its detail, which
    is made if it isn't loaded and is then fresh, so the card's page opens
    without a request;
  - a deleted card leaves the lists, and its detail is removed.
- **No request follows, with one exception**: the detail of a deleted card
  that's being fetched. Removing it would cancel the fetch, so it's
  invalidated instead.
- **The later `updated_at` wins**, compared as times, for answers and events.
  A tie goes to the incoming card.
- **A write doesn't make a list fresh.** An invalidated list stays
  invalidated, and its age counts from its last fetch. An event doesn't make
  a detail that was invalidated fresh either.
- **An answer is written only if the user who sent the request is still the
  one logged in**, checked once, before it's first written. The mutation may
  ask identity's client that, and nothing else.
- **A 404 invalidates the card's queries.** Other failures change nothing.

### A write during a fetch

- **It's made again once the fetch ends**, whichever of the service's queries
  is being fetched. If the fetch succeeded, it's made onto the result, before
  anything renders; several are made in order, then forgotten. If the fetch
  failed or was cancelled, the query is only marked stale.
- **A write made again covers the lists and a loaded detail.** It never makes
  or removes a detail: the card may have been deleted since.
- **It needs no check of the user**: clearing the cache cancels the fetch.
- **Events do the same, for every service**: `handleStreamEvent` calls the
  binding's `handle` again. So a `handle` must be safe to run twice with the
  same event.

### Invalidating

- **An invalidation lets a fetch under way finish.** The query is invalidated
  again after it: on screen it's fetched then, and otherwise when it's next
  read. Several invalidations during one fetch share the fetch that follows.
- **The mark survives a fetch that fails or is cancelled**, without a
  request, so a failing server isn't asked again at once.
- **A paused fetch counts as under way**: a retry waits while the tab is
  hidden.
- **Every invalidation goes through `invalidateKey`** in
  `src/api/invalidate.ts`. Lint forbids `invalidateQueries` elsewhere.
  Clearing the cache when the user changes isn't an invalidation: it cancels
  what's under way.

## Alternatives considered

- **Showing a change before the answer.** It needs a pending card, and an
  undo for each failure that keeps what events brought meanwhile.
- **Leaving the form at once.** When the save fails, the text is lost.
- **Remembering changed cards for good**, and writing them onto every later
  fetch. A created card that was deleted elsewhere would keep showing.
- **Fetching again after each write during a fetch.** The old data shows for
  a moment.
- **Fetching an invalidated query again on each event**, or not writing
  events into it. A failing server would get a request per event, or a list
  on screen would stop following the stream.

## Consequences

- A change shows as soon as the server answers, connected or not, and a
  delete no longer fails a page's load.
- "Cancel" during a save waits for an older fetch of the card, if one is
  running, and then shows the new title. When the save's page change cancels
  that fetch instead, the card is asked for at its next visit.
- An invalidation during a fetch costs one more request, and the first
  answer may show for a moment.
- When a fetch fails after an invalidation, a page on screen can stay
  outdated until it's next read. A list does too, though it goes on following
  events.
- `updated_at` can't order a change against a deletion. A created card that
  another device deletes before its answer comes, or during the fetch it's
  written onto while the stream is down, shows until the next fetch.
- A deletion's event handled twice can ask for the card's detail twice.
- `PUT /api/library/cards/{id}` answers 200 instead of 204, a change that
  ships with the client app.
- Lint enforces `invalidateKey`. Unit tests cover each order of answer, event
  and fetch, and each way a fetch ends; browser tests cover page loads. Only
  this record says that a `handle` must be safe to run twice.
