# 0075. One client owns the tab's session

- Status: Accepted
- Date: 2026-12-29
- Tags: front-end, architecture, security, ux
- Consolidates:
  [0067](archive/0067-the-tabs-session-owned-by-a-client-outside-react.md),
  [0070](archive/0070-another-tabs-login-says-who-logged-in.md),
  [0073](archive/0073-a-401-ends-only-the-session-its-request-was-sent-with.md)
- Amends: [0030](0030-server-state-owned-by-tanstack-query.md) (a card mutation
  no longer asks identity's client whether the user is still the same one),
  [0031](0031-generated-api-types-and-typed-fetch-client.md) (a query
  is also retried after a 401 for a request sent before the last login),
  [0054](0054-client-app-authentication.md) (the session client says whether
  the tab has a session; the login and registration pages don't ask who is
  logged in while the tab is logged out; the session client keeps the ID of
  the user, and nothing else of them; another tab's login says whose it
  is, and keeps the page or reloads it; a 401 for a request sent before the
  last login doesn't end the session; the app needs `BroadcastChannel`, where
  0054 has a tab do without it),
  [0057](0057-client-app-error-reports.md) (the error reporter starts over
  after the same user's login in another tab too),
  [0061](0061-generic-client-code-in-kit-and-layered-imports.md) (a
  `src/session/` layer between `src/kit/` and `src/api/`),
  [0068](0068-registration-creates-an-account-and-no-session.md) (what it
  changed in 0067 is stated here) and
  [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)
  (a deleted card's fetch that gets a 401 for a request sent before the last
  login ends with the mark too, and a mutation asks the session client, not
  identity's, whether the user changed)

## Context

A tab learns that its session changed from many sides: its own login and
logout, a request's 401, another tab, and the event stream
([0065](0065-card-changes-pushed-over-server-sent-events.md)). Two of them
can report the same end. The query cache holds the user, who is server state
([0030](0030-server-state-owned-by-tanstack-query.md)), but not what only the
tab knows: that a logout is under way, or that it already left.

The browser's tabs share the session cookie, so a login in one replaces the
session of all. After a renewal, everything on another tab's screen is still
right. After someone else's login, none of it is. And a request sent with the
last session can be answered `401 unauthenticated` after the login, though
the new session is fine. The 401 doesn't say which session it's about, and
the client app can't read the cookie.

A request also goes on after a logout, which clears the cache. Its answer may
be written only for the user who sent it
([0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)).

## Decision

### The session client

- **`sessionClient`, in `src/session/`, owns the tab's session.** It holds one
  state: `unknown`, `logged-in`, `logging-out` or `logged-out`. It knows
  nothing of React, TanStack Query or the router. There is one instance,
  imported by name.
- **`src/session/` is a layer of its own**: `src/kit/` ← `src/session/` ←
  `src/api/` ← the rest. It imports only `src/kit/`. The layers above import
  it through its index, except `src/shared/`, which has no use for it.
- **It keeps the user's ID, and nothing else of the user** (see "The user's
  ID"). The current user query stays the only source of the user the app
  shows. React reads the state with `useSyncExternalStore`, and shows that
  query's user in `logged-in` and `logging-out`.
- **Whatever learns something about the session reports it by name, and the
  client decides what follows:**

  | What happened | In state | Next state | Other tabs told |
  |---|---|---|---|
  | The server said a user | `unknown`, `logged-out` | `logged-in` | no |
  | The server said nobody | `unknown` | `logged-out` | no |
  | This tab logged in | any | `logged-in` | yes |
  | This tab's logout started | `logged-in` | `logging-out` | no |
  | This tab's logout succeeded | any | `logged-out` | yes |
  | This tab's logout failed | `logging-out` | `logged-in`, or below | no, or below |
  | A request's 401 said it ended | `logged-in` | `logged-out` | yes |
  | The stream said it ended | `logged-in` | `logged-out` | no |
  | Another tab said it ended | `logged-in` | `logged-out` | no |
  | Another tab logged in | any | `logged-in` | no |

  In any other state a report changes nothing, so a second report of the same
  end is harmless.
- **An end carries who said it**, `api-request`, `event-stream` or
  `other-tab`, not why the session ended.
- **The first end during a logout waits for the logout's answer.** A success
  makes it moot. A failure leaves with that end, which the other tabs are
  told only if it's an `api-request` one.
- **The current user query reports its own answer**, a user or 401
  unauthenticated, whoever asked. Any other failure, a cancelled request's
  included, says nothing about the session and reports nothing.
- **The session channel, a `BroadcastChannel`, is the client's alone.** A
  login's message carries the user's ID, and nothing else crosses. A tab
  announces only what it alone knows: its own login and logout, and a 401 on
  its own request. The relay already tells every tab of the stream's end, and
  announcing what another tab said would echo.
- **The app needs `BroadcastChannel`, and has no fallback for a browser without
  it.** Every browser the build targets has it.
- **Listeners hear each change** before the call that reported it returns, and
  before the other tabs are told.

### The user's ID

- **The ID is part of the state.** `logged-in` and `logging-out` have one, and
  `unknown` and `logged-out` have none, so only a report that moves the state
  sets or clears it.
- **Two places know who is logged in**: the query cache, which has the whole
  user, and the client, which has the ID. Each change updates both, one right
  after the other. The table says which goes first:

  | What happened | First | Then |
  |---|---|---|
  | The server said a user | the client gets the ID | the cache gets the user |
  | This tab logged in | the cache gets the user | the client gets the ID |
  | This tab logged out | the cache drops the user | the client drops the ID |
  | The session ended | the client drops the ID | the cache drops the user |
  | Another tab logged in, same user | nothing changes | nothing changes |
  | Another tab logged in, anyone else | the client gets the new ID | the cache goes with the reload |

- **After both, the client has an ID exactly when a user is cached, and it's
  that user's.** No answer to a request and no other tab's message is handled
  in between.
- **Another user's login in another tab is the exception**: the client has the
  new ID while the cache keeps the last user until the reload. The user has
  then changed, so no answer to the last user is written meanwhile.
- **Nothing else can part them.** A cached user is never asked for again, and
  clearing the cache cancels a request for the user, which then reports
  nothing.
- **The client never gives the ID out.** It compares it, and answers two
  questions: whether the user changed (`watchForUserChange`), and whether
  another tab's login is the tab's own user's.
- **`watchForUserChange()` returns a function that says whether the user
  logged in now is another than at the call, or nobody.** It compares the two
  moments, not what came between, where `watchForLogin` tells of any login
  since. A watch that starts with nobody logged in always says changed. Like
  `watchForLogin`, it subscribes to nothing.
- **A mutation starts that watch when it sends its request, and asks it once,
  before it first writes the answer** (0072). A 404 that says the card was
  deleted is such an answer too. What the answer is worth:
  - **after a logout or an end: nothing.** It isn't written, whatever it says.
    What the server stored is loaded after the next login;
  - **after a logout and a login of the same user in this tab: as much as
    before.** It's about that user's own card, and the cache is theirs again,
    whoever logged in between. A later version of the card still wins (0072);
  - **after a login as someone else: nothing**, as after a logout.

### What the app does about a change

- **A mutation changes the cache for what this tab did, and one listener, in
  `src/app/session/`, for what the tab was told.** A mutation reports last, so
  whoever hears it finds the cache already changed. Where to go next is its
  caller's ([0036](0036-pages-read-route-data-components-take-props.md)).
- **Clearing the cache is the same each time.** The current user and the
  current session, which mounted components watch, go back to no data, since a
  watcher isn't told of a removal, and a request for either is cancelled, so
  its late answer can't bring the last user back. Everything else is removed.
- **This tab's login** clears the cache and writes the new user, with nothing
  awaited between, so no component renders without one. **Its logout** clears
  the cache.
- **An end** clears the cache and leads to the login page, which says the
  session ended, with the current URL as `redirect`.
- **Another tab's login is one of two changes**, which the client tells apart
  by the ID it had before, so a listener compares nothing:
  - **`other-tab-renewed`, the tab's own user's**, keeps the page, the cache
    and the stream. Only the current session is asked for again, since the new
    one ends later, and a request for it under way is cancelled;
  - **`other-tab-changed-user`, anyone else's, or any login when the tab has no
    user**, hides the whole document, dialogs and toasts included, and reloads
    it. The browser would show the old one until the new one arrives.
- **`logged-out` is trusted.** Nothing asks the server to confirm it: neither
  the login and registration pages nor the navigation asks who is logged in.
  The check of the pages behind the login (`_authenticated`) still does, which
  is how a tab that missed another tab's login finds out.

### A 401 for a session that a login replaced

- **`unwrap` in `src/api/http.ts` watches each request for a login**, this
  tab's or another's, through the client's `watchForLogin`. The `ApiError` of
  an HTTP failure says whether one came, decided once, when it's made. Every
  request goes through `unwrap`, so no query or mutation watches for itself.
- **Such a 401 isn't an end.** The listener reports every other `401
  unauthenticated` of the query and mutation caches, but the current user
  query's own.
- **A query is asked again**, as a retry of the same fetch, so a page's load
  that waits for it goes on waiting. The limit on retries doesn't apply: each
  of these takes another login. Nothing checks whose login it was: one in this
  tab has cancelled its queries, and another user's reloads the page.
- **A mutation fails, and isn't sent again on its own.** `errorMessage` says
  that the user logged in again at the same time, and to try again. The form
  keeps what was typed. For any other `401 unauthenticated` it says nothing,
  since the app is leaving for the login page.
- **The event stream needs no watch.** `EventSource` doesn't tell the page that
  it got a 401, so the stream opens again after its backoff (0065).

## Alternatives considered

- **A React hook or context.** Most sources are outside React: a query's
  answer, a channel, the stream's relay. Each would need a function handed
  down, and a guard against every other source.
- **The client in another layer.** `src/api/` holds what talks to the server,
  and `src/kit/` knows nothing of the app. `src/api/` uses the client, so it
  can't be in `src/app/`.
- **A client that holds the whole user.** The user is server state in the
  query cache, and a component could read a copy that disagrees with it. The
  ID changes only with the user, and nothing outside the client can read it.
- **Comparing IDs from the query cache**, as until now. Each mutation of every
  service would keep the sender's ID and compare it by hand, and the listener
  too.
- **Counting the changes of user**, as `watchForLogin` counts logins. It would
  drop a user's own answer after they logged out and in again.
- **A client that clears the cache itself.** It would decide both what
  happened and what the app does about it, and need a query client to test.
- **Asking the server who is logged in** after each change or 401. It costs a
  request each time, and the last user's data stays on screen until the
  answer.
- **Refreshing the page in place for another user.** Built first, in #229.
  Toasts, dialogs, the stream and requests under way each needed handling of
  their own, and so would whatever is added later. A reload drops it all.
- **Reloading after every login.** A renewal would lose what's typed.
- **The server accepting the last session for a moment after a login.** A
  token planted before a login must be worthless after it.
- **Cancelling the requests under way at each login.** The server may already
  have saved a card whose request is cancelled.
- **The time of the login, or the session's ID, to tell a 401 apart.** A clock
  can be set back, and the ID would have to reach every tab.
- **Sending the mutation again on its own.** In the tab that logs in, the new
  user may be another, whose account would get the last user's card.

## Consequences

- A tab that missed another tab's login shows the login and registration pages
  to a logged-in user until it opens a page behind the login or reloads.
- Another user's login costs each other tab a full load of the same URL, where
  a card of the last user's shows "Card not found".
- After a renewal, the server closes the last session's stream, and
  `EventSource` opens it again after 3 seconds. A login that takes longer has
  that refused, and the stream waits for its backoff, 30 seconds. Until then
  the tabs work as disconnected.
- The error reporter starts over after every login, since a report is logged
  with the session of the request that sends it. One sent after a renewal
  lacks the steps before it.
- **A 401 that arrives before the tab hears of the login still ends the
  session**, in every logged-in tab, and what was typed is lost. It takes an
  answer that overtakes the login's. A tab that hears of the login after it
  left goes back. One that had already heard of it, the tab that logged in
  included, stays on the login page until it opens a page behind the login.
- Clearing the cache drops the marks of deleted cards (0072). So an answer
  that comes after a logout and a login of the same user can show a card that
  was deleted elsewhere meanwhile, until the next fetch.
- Without the listener, an end and another tab's login change nothing in the
  cache. The root layout runs it, and tests of what it does start it.
- The one instance outlives a test, so the browser tests' setup resets it
  ([0043](0043-unit-and-component-tests-with-vitest.md)). A reload starts the
  fake backend over, so another user's login is tested end to end.
- Lint enforces the layer, and that the channel stays the client's. Only this
  record says who changes the cache, and keeps a new request function going
  through `unwrap`.
