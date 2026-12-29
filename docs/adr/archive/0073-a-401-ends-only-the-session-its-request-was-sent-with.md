# 0073. A 401 ends only the session its request was sent with

- Status: Superseded by
  [0075](../0075-one-client-owns-the-tabs-session.md)
- Date: 2026-12-29
- Tags: front-end, architecture, security, ux
- Amends: [0031](../0031-generated-api-types-and-typed-fetch-client.md) (a
  query is also retried after a 401 for a request sent before the last
  login, where only network failures and server errors were),
  [0054](../0054-client-app-authentication.md) (such a 401 doesn't end the
  session, and the call site reports it),
  [0067](0067-the-tabs-session-owned-by-a-client-outside-react.md) (the
  session's listener doesn't report a 401 as an end when a login came during
  its request),
  [0070](0070-another-tabs-login-says-who-logged-in.md) (the session client
  can say whether a login came since a given moment, where it stored nothing
  of the logins, and a request sent before a login no longer ends the session
  after it) and
  [0072](../0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)
  (a deleted card's fetch that gets such a 401 ends with the mark too, where
  any 401 was the exception)

## Context

A login replaces the browser's session, and the server deletes the last one.
A request sent with the last one can be answered `401 unauthenticated` after
the login, such as a save on a slow connection while another tab renews the
session. The tab is `logged-in`, so it takes the 401 for the end of the new
session: it leaves for the login page, what was typed is lost, and every
other tab leaves with it, the one that logged in included.

The 401 doesn't say which session it's about, and the client app can't read
the cookie. But a tab knows when it sent a request, and hears of every login,
its own and the other tabs'.

## Decision

### The mark

- **A request is watched for a login while it runs**, the tab's own or
  another tab's, and the `ApiError` of an HTTP failure says whether one came.
  That's decided once, when the error is made: a later login doesn't change
  it.
- **The session client does the watching.** It hears of every login, so it
  can say whether one came since the watch began. How it knows is its own
  business.
- **`unwrap` in `src/api/http.ts` starts the watch as the request is sent.**
  Every service's requests go through `unwrap`, so no query or mutation
  watches anything itself. A query's retry is a new request, with a watch of
  its own.
- **A 401 whose request a login came during is about the session that login
  replaced**, not the one the tab has now. The session's listener, the query
  client's retry rule and `errorMessage` each read that from the error, once
  they know it's a `401 unauthenticated`, so `src/shared/` still imports
  nothing from `src/session/`.
- **The session's listener doesn't report such a 401**, since it isn't an end
  of the session the tab has now. So the tab stays, the other tabs are told
  nothing, and a logout under way has no end to remember.

### What becomes of the 401

| Sent before the login | In the tab that logs in | In the same user's other tabs |
|---|---|---|
| A query | Its login cancelled it | Asked again |
| A mutation | Fails, with a message | Fails, with a message |
| The event stream | Opened again after the backoff | The same |

Another user's login reloads the other tabs (0070), which drops all three.

- **A query is asked again as a retry**, by the query client's `retry`, after
  the usual delay. It's still the same fetch, so a page's load that waits for
  it goes on waiting instead of failing, and the listener never hears of the
  401. The limit on retries doesn't apply: each of these takes another login.
- **Nothing checks whose login it was.** Only the same user's login in another
  tab leaves a query waiting. Another user's reloads the page (0070), and a
  login in this tab clears the cache, which cancels its queries.
- **A mutation fails, and isn't sent again on its own.** The form stays, with
  what was typed, and the user can submit it again.
- **The event stream needs no watch.** `EventSource` doesn't tell the page
  that it got a 401, so the stream's 401 never ends the session: the tab
  that holds the stream opens it again after the backoff (0065). A
  `session.ended` is taken as before: the server doesn't send it for a
  session that a login replaced.

### What the user reads

- **`errorMessage` words this 401**: "Couldn't save your edits, because you
  logged in again at the same time. Try again.", with the call site's action.
  It comes before any module's wording, as the check for an ended session
  does, and shows as a toast, like any failure that no field shows
  ([0041](../0041-feedback-toasts-page-states-and-navigation-progress.md)). The
  request was refused, so nothing was saved, and trying again is safe.
- **For any other `401 unauthenticated` it still says nothing**: the app is
  leaving for the login page.

## Alternatives considered

- **Asking the server who is logged in after each 401**, and leaving only if
  nobody is. It needs no watch, but costs a request at each end of a session,
  and the last user's data stays on screen until the answer, or for as long
  as the server can't be reached.
- **The server accepting the last session for a moment after a login.** A
  token planted before a login must be worthless after it.
- **Cancelling the requests under way at each login.** The server may already
  have saved a card whose request is cancelled, and the app couldn't tell.
- **The time of the login, or the session's ID, as the mark.** A clock can be
  set back. The ID would have to reach every tab, which the session channel
  doesn't carry on purpose. Whether a login came during the request is
  enough.
- **A count of the logins on each error**, for the session client to compare
  with its own. Every HTTP failure would carry a number that means something
  only to the client, and what an error means would change with the next
  login.
- **Watching in each mutation and query.** One that forgets it ends the
  session again.
- **An error of its own kind, made in `unwrap`.** The API layer would then
  decide what follows from the 401. The error only states a fact, that a
  login came during its request, and whoever reads it decides what follows.
- **The listener asking for the query again once it has failed.** A page's
  load that waited for it would have failed too, and shown the error page.
- **Sending the mutation again on its own.** In the tab that logs in, the new
  user may be another, whose account would get the last user's card.
- **The generic "Something went wrong"**, or no message. The first hides that
  trying again works; after the second, the button seems to do nothing.

## Consequences

- A login no longer costs a tab what's typed in it because of a slow request.
- **A 401 that arrives before the tab hears of the login still ends the
  session**, as nothing tells it apart yet. That takes a request that reaches
  the server just after the login deleted the last session, and an answer
  that overtakes the login's. Every logged-in tab then leaves for the login
  page, and what was typed is lost. A tab that hears of the login after it
  left goes back. One that had already heard of it, the tab that logged in
  included, stays on the login page until the user opens a page behind the
  login, which finds the new session.
- A page's load that meets such a 401 takes about a second longer. In a
  hidden tab, the query is asked again once the tab shows, as any retry is.
- A user who left the form for the login page reads the message there or on
  the next page, without the form. If someone else logged in, they read it
  instead. It says nothing of the card.
- Unit and browser tests cover which logins count, browser tests the listener,
  the retry and the message, and an end-to-end test a query and a save held
  until after another tab's login. Only this record keeps a new request
  function going through `unwrap`.
