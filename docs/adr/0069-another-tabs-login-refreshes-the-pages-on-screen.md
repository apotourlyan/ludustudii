# 0069. Another tab's login refreshes the pages on screen

- Status: Accepted
- Date: 2026-12-25
- Tags: front-end, architecture, security
- Amends: [0067](0067-the-tabs-session-owned-by-a-client-outside-react.md)
  (another tab's login refreshes the queries on screen, where 0067's reset
  removes them after every change),
  [0054](0054-client-app-authentication.md) (the cache isn't cleared on
  another tab's login, and the pages that need a user mount again when the
  user changes) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (an event
  never makes an invalidated query fresh, and no invalidation cancels a
  fetch under way: not the stream's opening, a deletion's event or a
  mutation)

## Context

A tab stays where it is when another tab logs in. 0067 has it remove every
query but the current user's and session's, but a mounted page isn't told of
a removal. It keeps watching the removed queries, while the requests and the
stream's events that follow fill new ones: the page shows the last user's
cards, or, when the same user renewed the session, stops following changes.

A page also holds what its queries don't: a half-written card stays in its
form, and would be saved into the next user's account.

The tab can't tell at once whose login it was. The session channel says only
that one happened, and the answer about the current user comes later.

## Decision

- **Another tab's login refreshes the cache** (`refreshUserData`). The
  current user and session are reset and the mutations cleared, as on any
  change. Of the other queries, those nothing mounted watches are removed,
  and the watched ones are invalidated, so they refetch for whoever is
  logged in now.
- **Every other change still clears it** (`clearUserData`). A logout or an
  end leads to the login page, where a refetch could only answer 401, and
  this tab's own login comes from a page with no user's data on it.
- **The pages behind the login are keyed by the user's ID.** The check of
  `_authenticated` returns the ID, and its layout gives it to the `Outlet`
  as its key. A change of user mounts the pages again, with empty forms. A
  renewal keeps them, and what's typed in them.
- **Neither is enough alone.** With the refresh alone, the new user's list
  is right, but the last user's half-written card stays in the form. With
  the key alone, a renewal, whose ID is the same, mounts nothing again, and
  the page goes on watching removed queries.
- **A page loaded for another user is hidden.** Once the tab knows who
  logged in, the layout compares them with the user the page was loaded for,
  and shows it as loading while they differ. The page stays mounted, since
  its load waits for its requests.
- **Hiding a page covers its dialogs.** A dialog renders outside the page, so
  hiding the page doesn't hide it. The layout says through a context that the
  page is hidden, and the shared dialog component is closed while it is. Any
  new component that renders outside the page, such as a menu or a popover,
  reads the same context in `src/shared/ui/`.
- **An event never makes an invalidated query fresh.** Its write says what
  one card is now, not that the rest is current. A query that was
  invalidated before the write is marked again after it, without a request,
  so its next read asks the server. This holds for every event, whoever is
  logged in, and however a fetch under way ends.
- **An invalidation doesn't cancel a fetch under way.** A watched query has
  data, so by default invalidating it cancels its refetch, and a page's load
  that waits for that refetch fails: the error page shows, and a form loses
  what's typed. The stream reopens after every login and invalidates its
  queries, and a deletion's event or a mutation can come at any time. So
  every invalidation goes through one helper, `invalidateKey` in `src/api/`.
  It lets every fetch under way finish, and invalidates its query again
  after, since the fetch may have read the server before the change.
- **A query marked stale during a fetch stays stale however that fetch ends.**
  One that succeeds stores data that may be older than the change. One that
  is cancelled, as when the page that shows the query leaves, has TanStack
  Query restore the state from before it, without the mark. So the query is
  marked again after any of them, and after one that failed or was cancelled,
  its next read asks. A paused fetch counts as under way: a retry waits while
  the tab is hidden, and goes on once it shows again.
- **The refresh is the one exception.** It cancels, since a request under way
  was sent for the last user, and the page's load starts again right after
  it.

A query kept through another tab's login holds the last user's data until its
refetch succeeds. Four things keep that data off the screen:

- a load that fails shows the error page in place of the page;
- a load that succeeds has the new user's data, and the new key mounts the
  page on it;
- after a failure, no event makes the kept data pass for fresh, so "Try
  again" asks the server;
- until the load ends, the layout hides the page.

Before that, while the tab asks who logged in, the page stays as it was, with
only the app's name in the navigation: it may be the same user's, with a card
half written.

## Alternatives considered

- **Resetting the watched queries**, to no data. The last user's data would
  go at once, but the pages read their queries with suspense: on a renewal
  they would show as loading, and a refetch that failed would take the form
  down.
- **Mounting the pages again after every login.** Simpler, but a renewal
  would lose what's typed, and renewing is what the session-ending alert
  asks for.
- **Waiting for the user, then clearing for another and refreshing for the
  same.** It keeps none of the last user's data past the answer. Tried two
  ways: one flashed the error page before "Card not found", and the other
  sometimes lost a renewal's form.
- **Unmounting the last user's page** once another user is known, rather than
  hiding it. When the last component watching a query goes, its request is
  cancelled, and the load that waits for it shows the error page.
- **Refetching an invalidated query on each event.** A failing server would
  get a request per event.
- **Not writing events into an invalidated query.** After a failed refetch,
  a list on screen would stop following the stream.
- **A page's load that asks again when its request is cancelled.** It would
  need every new page to remember it, and a load cancelled twice would still
  fail. Cancelling saves no request either: the server gets both.

## Consequences

- A renewal in another tab costs a refetch of what's on screen, and changes
  nothing the user sees.
- A renewal whose refetch of the card fails still replaces the edit page with
  the error page, and what was typed is lost, as before.
- A refetch that fails after the stream reopens no longer hides the changes
  missed meanwhile once an event arrives: the next read asks again.
- After an invalidation, the new fetch starts once the one under way ends,
  so the page may show the first answer for a moment.
- After a renewal, a page follows its queries again: saving or deleting a
  card that's gone shows "Card not found", as it does without a renewal.
- Lint enforces that every invalidation goes through the helper: it forbids
  `invalidateQueries` anywhere else, but for the refresh. The rest is
  enforced by browser tests with two pages, for another user's login and for
  the same user's, and by the unit tests of the cache, the helper and the
  stream's events.
