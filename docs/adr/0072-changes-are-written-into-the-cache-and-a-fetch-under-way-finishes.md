# 0072. Changes are written into the cache, and a fetch under way finishes

- Status: Accepted, Amended by
  [0075](0075-one-client-owns-the-tabs-session.md) (a
  deleted card's fetch that gets a 401 for a request sent before the last
  login ends with the mark too, since that 401 doesn't end the session; and a
  mutation asks the session client, with `watchForUserChange`, whether the
  user changed, and nothing of identity's),
  [0081](0081-a-tab-applies-card-changes-in-order.md) (numbers order changes,
  not `updated_at`; the answer to a save or a delete is written in its turn, a
  save's makes the card's detail only when nothing newer is known, and either
  can wait for changes the tab missed)
- Date: 2026-12-27
- Tags: front-end, back-end, api, architecture
- Supersedes:
  [0069](archive/0069-an-invalidated-query-stays-stale-until-a-later-fetch.md)
- Amends: [0030](0030-server-state-owned-by-tanstack-query.md) (a card
  mutation writes its answer into the cache, a 404 as a deletion, instead of
  invalidating, and asks identity's client whether the user is still the same
  one) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (a create and
  an update answer with the card, the later version of a card wins, a
  deletion marks the card's detail deleted instead of invalidating it, an
  event never makes an invalidated query fresh, and an event or an
  invalidation lets a fetch under way finish)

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
- **The forms and the delete dialog wait for the answer. The mutation then
  writes it**, through the functions that write events. No request follows.
- **A created or updated card** goes into the lists and into its detail, which
  is made if it isn't loaded and is then fresh, so the card's page opens
  without a request.
- **Every deletion is written the same way**, whether it comes from this tab's
  delete, an event, or a 404 `not_found` to a save or a delete: the card is
  taken out of the lists, and its detail, if it's loaded or being fetched, its
  first load included, is marked deleted. A detail's data is a card or that
  mark, and its type makes every reader check which.
- **Deleted is final for the detail.** No answer or event puts the card back
  into it. A fetch of it that was running ends with the mark, however it's
  answered, except by a 401, which ends the session. A later one doesn't ask
  the server, with one exception (see Consequences).
- **A page whose card is marked deleted shows "Card deleted".** "Card not
  found" stays for a 404 when the page asks the server: a wrong address, a
  card deleted earlier, or a deletion missed while the stream was down.
- **The later `updated_at` wins**, compared as times, for answers and events.
  A tie goes to the incoming card.
- **A write doesn't make a list fresh.** An invalidated list stays
  invalidated, and its age counts from its last fetch. An event doesn't make
  a detail that was invalidated fresh either.
- **An answer is written only if the user who sent the request is still the
  one logged in**, checked once, before it's first written. The mutation may
  ask identity's client who is logged in when it sends the request, and
  whether they still are when it's answered, and nothing else.
- **Only a 404 with the API's own code, `not_found`, counts as a deletion.**
  Any other failure changes nothing, and any other 404, such as a proxy's, is
  a failure like the rest.

### A write during a fetch

- **It's made again once the fetch ends**, whichever of the service's queries
  is being fetched. If the fetch succeeded, it's made onto the result, before
  anything renders; several are made in order, then forgotten. If the fetch
  failed or was cancelled, its query is left invalidated.
- **It's made once after each fetch that was under way when the change
  came.** If another fetch is under way by then, such as the one that follows
  an invalidation, that one started after the change, so it has it. If that
  one fails or is cancelled, its query stays invalidated.
- **A write made again covers the lists and a loaded detail.** It never makes
  a detail: the card may have been deleted since.
- **It needs no check of the user**: clearing the cache cancels the fetch.
- **Events do the same, for every service**: `applyEvent` calls the binding's
  `handle` again. So a `handle` must be safe to run twice with the same event.

### Invalidating

- **An invalidation lets a fetch under way finish.** The query is invalidated
  again after it: on screen it's fetched then, and otherwise when it's next
  read. Several invalidations during one fetch share the fetch that follows.
- **The query stays invalidated through a fetch that fails or is cancelled**,
  without a request, so a failing server isn't asked again at once.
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
- The mark goes with the cache: after a reload, or once the detail has been
  unused for a while, the same address says "Card not found".
- Deleting a card on its own page shows "Card deleted" until the list opens, or
  until the loading page, which any page that takes over a second to load
  shows.
- "Cancel" during a save waits for an older fetch of the card, if one is
  running, and then shows the new title. When the save's page change cancels
  that fetch instead, the card is asked for at its next visit.
- An invalidation during a fetch costs one more request, and the first
  answer may show for a moment.
- If the stream opens and a card is then deleted during one fetch of it, the
  card is asked for once more. Its page still shows "Card deleted".
- When a fetch fails after an invalidation, a page on screen can stay
  outdated until it's next read. A list does too, though it goes on following
  events.
- `updated_at` can't order a change against a deletion. A created card that
  another device deletes before its answer comes, or during the fetch it's
  written onto while the stream is down, shows until the next fetch.
- `updated_at` is when a save's transaction started. Of two overlapping saves
  of a card, the one stored last can have the earlier time, and tabs then
  show the other until the next fetch.
- A new card that another device edits before the create is answered opens
  with the original text until its next fetch.
- `PUT /api/library/cards/{id}` answers 200 instead of 204, a change that
  ships with the client app.
- Lint enforces `invalidateKey`. Unit tests cover each order of answer, event
  and fetch, and each way a fetch ends; browser tests cover page loads.
  Nothing but each service's tests checks that a `handle` is safe to run
  twice.
