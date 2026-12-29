# 0067. The tab's session owned by a client outside React

- Status: Accepted, Amended by
  [0068](0068-registration-creates-an-account-and-no-session.md) (a
  registration changes neither the tab's session nor its cache: only a login
  does),
  [0070](0070-another-tabs-login-says-who-logged-in.md) (the login
  message and the session client carry the user's ID, another tab's login
  makes the state `logged-in` rather than `unknown`, and the listener keeps
  the page or reloads it),
  [0073](0073-a-401-ends-only-the-session-its-request-was-sent-with.md) (the
  session's listener doesn't report a 401 as an end when a login came during
  its request)
- Date: 2026-12-22
- Tags: front-end, architecture, security
- Amends: [0054](0054-client-app-authentication.md) (the session client says
  whether the tab has a session, where 0054 inferred it from the current
  user query and ruled out an authentication store; the current user query
  still says who the user is; the login and registration pages don't ask
  who is logged in while the tab is logged out, where 0054 had them ask
  once per visit) and
  [0061](0061-generic-client-code-in-kit-and-layered-imports.md) (a
  `src/session/` layer between `src/kit/` and `src/api/`)

## Context

A tab learns that its session changed from many sides: its own login,
registration and logout, a request's 401, another tab, and the event stream
([0065](0065-card-changes-pushed-over-server-sent-events.md)). Nothing owns
the result. Whether the tab has a session is inferred from the query cache,
where a cached user means logged in and a pending logout mutation means
logging out. The identity mutations reset the cache and tell the other tabs;
the session watcher does the same for a 401, and part of it for the others.

Each new source adds a path, a guard, and a function passed down to reach the
watcher. The cases that go wrong are those where two sources report the same
end: the server says the session ended before this tab's logout answers, or
another tab announces an end this one already followed.

0054 ruled out an authentication store because it would be a second copy of
the user, who is server state
([0030](0030-server-state-owned-by-tanstack-query.md)). What is missing isn't
the user. It's the tab's own state, which no server response holds: that a
logout is under way, or that this tab already left.

## Decision

- **`sessionClient`, in `src/session/`, owns the tab's session.** It holds
  one state: `unknown`, `logged-in`, `logging-out` or `logged-out`. It knows
  nothing of React, TanStack Query or the router. A tab has one session, so
  there is one instance, imported by name.
- **`src/session/` is a layer of its own**, for the state of the tab's
  session, which isn't server state and isn't generic:
  `src/kit/` ← `src/session/` ← `src/api/` ← the rest. It sits below its
  lowest user, as 0061 places generic code: the login, the logout and the
  card mutations are in `src/api/`. It imports only `src/kit/`, and the
  layers above import it through its index, except `src/shared/`, which has
  no use for it. The session channel moves there.
- **It never sees the user.** The current user query stays the only source of
  who is logged in. A login or a registration tells the client only that it
  happened.
- **Whatever learns something about the session tells the client, by name,**
  and decides nothing itself:

  | What happened | In state | Next state | Other tabs told |
  |---|---|---|---|
  | The server said a user | `unknown`, `logged-out` | `logged-in` | no |
  | The server said nobody | `unknown` | `logged-out` | no |
  | This tab logged in or registered | any | `logged-in` | yes |
  | This tab's logout started | `logged-in` | `logging-out` | no |
  | This tab's logout succeeded | any | `logged-out` | yes |
  | This tab's logout failed | `logging-out` | `logged-in`, or below | no, or below |
  | A request's 401 said it ended | `logged-in` | `logged-out` | yes |
  | The stream said it ended | `logged-in` | `logged-out` | no |
  | Another tab said it ended | `logged-in` | `logged-out` | no |
  | Another tab logged in | any | `unknown` | no |

  In any other state, a report changes nothing, except an end during a
  logout (below). That one rule replaces the guards: a second report of the
  same end finds `logged-out`.
- **An end carries its source**, one for each of its three rows:
  `api-request` (a request's 401), `event-stream` (`session.ended`) or
  `other-tab` (another tab's logout, or an end that tab found). The client
  knows who said the session ended, not why it did.
- **An end during a logout is remembered.** The logout's success makes it
  moot. If the logout fails, the tab leaves with that end and its source,
  rather than show a user whose session is gone, and tells the other tabs
  as that end's own row says: for an `api-request` end, and not for the
  others.
- **The current user query reports its own answer**, a user or 401
  unauthenticated, whoever asked: the route guards, or the navigation on a
  page that has no guard. Any other failure says nothing about the session
  and reports nothing.
- **The client tells the other tabs, and hears them.** The session channel is
  its own, and nothing else uses it. A tab announces only what it alone
  knows: what it did itself, or a 401 on its own request. The relay already
  tells every tab of the stream's end (0065), and announcing what another
  tab said would echo between them.
- **It offers one subscription**, a set of listeners
  ([0061](0061-generic-client-code-in-kit-and-layered-imports.md)), which
  hears each change, an end with its source. Listeners run before the call
  that reported it returns, and before the other tabs are told.
- **A mutation updates the cache for what this tab did, and the listener
  for what the tab was told.** A login, a registration or a logout resets
  the cache in its mutation, which then writes the new user, as any
  mutation writes its answer, and where to go next stays its caller's
  ([0036](0036-pages-read-route-data-components-take-props.md)). It reports
  to the client last, so whoever hears the report, the listener, the error
  reporter or the other tabs, finds the cache already changed: the new user
  in it, or none.

  The reset is the same for every change. The current user and the current
  session, which mounted components watch, go back to no data rather than
  being removed, since a watcher isn't told of a removal, and a request for
  either that is under way is cancelled, so its late answer for the last
  user can't overwrite the new one. Everything else is removed. A login
  writes the new user right after the reset, with nothing awaited between,
  so a component that watches the current user never renders without one,
  and only then reports.
- **One listener in `src/app/session/` acts on what the tab is told:**
  - an end: reset the cache, and go to the login page, which says the
    session ended, with the current URL as `redirect`;
  - another tab's login: reset it, ask for the new user, and run the route
    checks and loaders again. The listener asks itself, whether or not the
    navigation observes the user, since a page whose route has no check
    that asks, such as "Page not found" or the login page that renews the
    session, has nobody else to ask; a route check that asks joins its
    request.

  For this tab's login, registration or logout it does nothing.

  The same process reports the 401s it sees in the query and mutation
  caches. The error reporter subscribes on its own, for its trail.
- **The `logged-out` state is trusted.** A logout's or an end's reset drops
  the current user and the current session without a request: the answer
  could only be a 401. While the tab is logged out, the login and
  registration pages' checks don't ask, since nobody is logged in, and the
  navigation's observer of the user is disabled. The check of the pages
  behind the login (`_authenticated`) still asks in that state. A logout
  or an end never runs it, since both lead to the login page, and it's how
  a tab that missed another tab's login finds out: a 401 leads to the
  login page, and a user opens the page and has the client `logged-in`.
- **React reads the state with `useSyncExternalStore`.** A user's data comes
  from the current user query, and is shown in `logged-in` and
  `logging-out`.

## Alternatives considered

- **Keeping the hook, with more guards.** Each source needs its own path into
  a React component, and a guard against every other source. #187 passed a
  function through three files to add one.
- **A React context.** The sources are mostly outside React: a query's
  answer, a broadcast channel, the stream's relay. Each would need a function
  handed down from the provider, as now.
- **The client in `src/api/identity/`.** `src/api/` holds what talks to the
  server and the cache of its answers. The tab's session is neither.
- **The client in `src/app/session/`**, next to its listener, with
  `src/api/identity/` announcing logins and logouts through listeners, as
  `src/api/` announces its responses. That covers who reports, but not who
  asks: a card mutation that settles must know whether its session is still
  the current one (#185), and `src/api/` can't import from `src/app/`.
- **The client in `src/kit/`.** That layer is generic code with no knowledge
  of the app, and this client knows what a login and a logout are.
- **A client that holds the user too**, as authentication libraries do. Their
  user comes from a token the client reads. Here it's server state in the
  query cache, and a copy could disagree with it.
- **A client that resets the cache itself.** Its rules could then be tested
  only with a query client, and it would decide both what happened and what
  the app does about it.
- **An instance per app, passed in the router's context** as the query client
  is. The mutations, the current user query and the relay would each need it
  passed down, which is what this record removes.
- **Asking the server on every change.** It gives one path for all of them,
  but costs a request per tab, and can't tell a session that ended from one
  that never was.
- **Confirming the 401 after a logout or an end**, and asking on the login
  and registration pages while logged out. It costs a request on every
  logout, end and visit to either page, to catch another tab's login that
  this tab missed, which the pages behind the login still catch.

## Consequences

- A new way to learn of a session's end is one call with a new source.
- The transitions are plain code, tested without a browser: each row of the
  table, each report that must change nothing, and an end during a logout.
- `useWatchSession`, `isLoggingOut`, `sessionReplacements` and the last answer
  `useVisitor` keeps go away. No session handler passes through the event
  code.
- After a logout or an end, the navigation shows the ways in at once, and
  nothing asks the server to confirm the 401: neither costs a request.
- While logged out, only a page behind the login asks who is logged in. Its
  failure shows that page's error, with the ways in on screen, where the
  navigation used to show the app's name alone.
- A tab that missed another tab's login, such as one without
  `BroadcastChannel`, shows the login and registration pages to a logged-in
  user until it opens a page behind the login or reloads. Logging in there
  again only starts a new session.
- The state and the query cache can disagree: the client may say `logged-in`
  while no user is cached. The code that changes the cached user is the
  current user query, the login's, the registration's and the logout's
  mutations, and the one listener, and the tests check the state and the
  cache together.
- Without the listener, a session's end and another tab's login change
  nothing in the cache. The root layout runs it for the app's life, and
  tests of what it does start it themselves; a form or a mutation needs no
  listener.
- One instance outlives a test, so the browser tests' setup resets it after
  each one ([0043](0043-unit-and-component-tests-with-vitest.md)).
- Lint enforces the new layer as it does the others, and `src/session/`'s
  index doesn't export the channel, which keeps the rest of the app off it.
  That a mutation changes the cache for what the tab did, and the listener
  for what it was told, is this record's to hold.
