# 0073. A 401 ends only the session its request was sent with

- Status: Accepted
- Date: 2026-12-29
- Tags: front-end, architecture, security, ux
- Amends: [0031](0031-generated-api-types-and-typed-fetch-client.md) (a
  query is also retried after a 401 for a request sent before the last
  login, where only network failures and server errors were),
  [0054](0054-client-app-authentication.md) (such a 401 doesn't end the
  session, and the call site reports it),
  [0067](0067-the-tabs-session-owned-by-a-client-outside-react.md) (an
  `api-request` end changes the state only if its request was sent after
  the last login) and
  [0070](0070-another-tabs-login-says-who-logged-in.md) (the session client
  counts the logins, where it stored nothing of them, and a request sent
  before a login no longer ends the session after it)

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

- **The session client counts the logins the tab hears of**, its own and the
  other tabs'. Nothing else changes the count.
- **`unwrap` in `src/api/http.ts` notes the count as the request is sent**,
  and the `ApiError` of an HTTP failure carries it. Every service's requests
  go through `unwrap`, so no query or mutation notes anything itself. A
  query's retry is a new request, with the count of its own time.
- **The session's listener passes the count on** with the `api-request` end
  it reports. The client compares it with the count now. If a login came in
  between, the report changes nothing: the tab stays, no listener hears of
  it, and the other tabs are told nothing. A logout under way doesn't
  remember it as an end either.
- **The rule is the client's alone.** `src/api/http.ts` offers the same
  question about an error, was its request sent before the last login, and
  puts it to the client. The query client's retry rule and `errorMessage`
  ask it there, so `src/shared/` still imports nothing from `src/session/`.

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
- **A mutation fails, and isn't sent again on its own.** The form stays, with
  what was typed, and the user can submit it again.
- **The event stream needs no mark.** `EventSource` doesn't tell the page
  that it got a 401, so the stream's 401 never ends the session: the tab
  that holds the stream opens it again after the backoff (0065). A
  `session.ended` is taken as before: the server doesn't send it for a
  session that a login replaced.

### What the user reads

- **`errorMessage` words this 401**: "Couldn't save your edits, because you
  logged in again at the same time. Try again.", with the call site's action.
  It comes before any module's wording, as the check for an ended session
  does, and shows as a toast, like any failure that no field shows
  ([0041](0041-feedback-toasts-page-states-and-navigation-progress.md)). The
  request was refused, so nothing was saved, and trying again is safe.
- **For any other `401 unauthenticated` it still says nothing**: the app is
  leaving for the login page.

## Alternatives considered

- **Asking the server who is logged in after each 401**, and leaving only if
  nobody is. It needs no mark, but costs a request at each end of a session,
  and the last user's data stays on screen until the answer, or for as long
  as the server can't be reached.
- **The server accepting the last session for a moment after a login.** A
  token planted before a login must be worthless after it.
- **Cancelling the requests under way at each login.** The server may already
  have saved a card whose request is cancelled, and the app couldn't tell.
- **The time of the login, or the session's ID, as the mark.** A clock can be
  set back. The ID would have to reach every tab, which the session channel
  doesn't carry on purpose. A count is enough: only the order matters.
- **Noting the count in each mutation and query.** One that forgets it ends
  the session again.
- **An error of its own kind, decided in `unwrap`.** The API layer would then
  decide what a 401 means for the session, which is the client's to say
  (0067).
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
- Unit tests cover the count and each state a marked 401 finds, browser tests
  the retry and the message, and an end-to-end test a query and a save held
  until after another tab's login. Only this record keeps a new request
  function going through `unwrap`.
