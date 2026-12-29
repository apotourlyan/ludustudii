# 0054. Client app authentication

- Status: Accepted, Amended by
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (a tab learns
  that its session ended from the event stream too, not only from a
  request's 401),
  [0068](0068-registration-creates-an-account-and-no-session.md) (registering
  doesn't log in: the register form logs in after it, and a login that fails
  then leads to the login page with `reason=registered`),
  [0075](0075-one-client-owns-the-tabs-session.md) (a session client says
  whether the tab has a session, which the current user query no longer
  implies; the login and registration pages don't ask who is logged in while
  the tab is logged out; the session client keeps the user's ID, beside the
  current user query, and nothing outside it reads that copy; the channel
  carries the user's ID with a login, not only the kind of change; another
  tab's login clears the cache only by reloading the page, when the user is
  another; a 401 for a request sent before the last login doesn't end the
  session, and the call site reports it; and the app needs `BroadcastChannel`,
  with no fallback for a browser without it), path renamed
  2026-12-07 (GET /api/users/me is now GET /api/users/current, to match
  /api/sessions/current), amended 2026-12-07 (the login page stays open to a
  logged-in user who comes to renew their session)
- Date: 2026-12-05
- Tags: front-end, security, ux

## Context

The backend authenticates with an HttpOnly session cookie
([0047](0047-cookie-sessions-and-cross-site-request-protection.md)). It
registers, logs in, logs out and reads the current user
(`GET /api/users/current`), and it answers `401 unauthenticated` on a route that
needs a session when the request has none. The client app knows nothing of
users yet. The learning cards are about to require a session, once they
have owners.

The client app can't read the cookie, so only the server knows whether a
session exists, and a session can end at any moment: at its idle or
absolute timeout, on logout in another tab, or when the server deletes it.

## Decision

### Where it lives

- **An `account` module** ([0035](0035-client-app-modules-by-user-activity.md))
  holds signing in and up, and later the account's settings and sessions.
  Its URLs start with the module: `/account/login` and `/account/register`.
- **`src/api/identity/`** holds the identity service's requests, queries
  and mutations, and its fake
  ([0030](0030-server-state-owned-by-tanstack-query.md),
  [0032](0032-stateful-fake-backend-with-msw.md)).

### Who the user is

- **The current user query (`GET /api/users/current`) is the only source of who
  is logged in.** A user means logged in, and 401 means logged out. There's
  no authentication store, no copy of the user in React state, and nothing
  in `localStorage`. The user is server state like any other (0030).
- **The current user is fetched once per app load.** Its query never goes
  stale and is never collected (`staleTime` and `gcTime` are `Infinity`),
  so checking it on each navigation reads the cache. The user changes only
  through this app's own login, registration and logout, and a session
  that ends elsewhere surfaces as the next request's 401.
- **When the user changes, the query cache is cleared:** after logging in,
  registering and logging out, before the next page loads. No data cached
  for one user may show for the next.

### Which pages need a user

- **A pathless layout route, `_authenticated`, wraps every page that needs
  a user.** Before any of its pages loads, it ensures the current user.
  When there's none, it redirects to `/account/login`, with the URL the
  user was going to as `redirect`.
- **The login and registration pages are outside it.** A user who is
  already logged in is sent on from them to their `redirect`, or home,
  except from the login page with `reason=renew`, which a logged-in user
  reaches from the session-ending alert to start a new session.
- **A redirect target must be on the app's own origin.** The `redirect`
  value is parsed with the browser's URL parser against the app's origin,
  and accepted only when the result has that same origin. The app then
  navigates to its path, query string and fragment, never to the value
  itself. Anything else, such as another site, a protocol-relative URL or
  a `javascript:` URL, falls back to home. Anyone can put any value
  in a link, so without this check a login could forward a user to an
  attacker's look-alike page.

### When a session ends

- **One handler in `src/app/` reacts to a session ending.** It watches the
  query cache and the mutation cache for `401 unauthenticated`. It clears
  the cache and navigates to the login page with the current URL as
  `redirect`, and the login page says the session ended.
  - Only that code counts. Login's `invalid_credentials` is the form's own
    error ([0053](0053-form-level-errors-for-rules-about-the-whole-form.md)).
  - This is the one failure that no call site reports itself
    ([0041](0041-feedback-toasts-page-states-and-navigation-progress.md)):
    a session's end is about the whole app, not about the action that
    found it.
- **No timer predicts the idle timeout.** Each use of a session extends
  it, so only the server knows when it ends. The client reacts to the 401.
- **The absolute end is announced.** The current session
  (`GET /api/sessions/current`) carries `ends_at`: when its absolute
  timeout ends it, however much it's used. Within the last 24 hours, the
  layout shows an alert with the time and "Log in again", which leads to
  the login page. Logging in again starts a new session. The alert can be
  dismissed. The backend adds this endpoint and field before the alert is
  built.

### Forms

- **Login** shows `invalid_credentials` as a form-level error (0053). A
  `429 too_many_requests` is a toast (0041) that says when to try again,
  from `Retry-After`.
- **Registration** has a "show password" toggle, not a second password
  field to confirm the first. Its checks mirror the server's rules and
  return the API's codes ([0038](0038-form-validation-errors.md)). They
  count a password's length in code points after NFC normalization, as
  the server does
  ([0046](0046-accounts-and-passwords.md)).
- **Password fields** set `autocomplete` (`current-password`,
  `new-password`), so password managers fill and suggest them.

### Tests

- **The fake keeps the session in memory** (0032). Its store knows which
  user is logged in. Scenarios start logged in, and one starts logged out.
  A reload starts over, as it does for cards.
- **The end-to-end tests log in once per worker**
  ([0034](0034-browser-tests-with-playwright.md)). A fixture registers a
  user for each worker and logs in through the API, and every test in that
  worker starts from the saved, logged-in browser state. A test that ends
  its session, such as a logout test, uses a user of its own. The login,
  registration and logout pages have their own tests.

## Alternatives considered

- **An authentication store or context next to the query cache.** This is
  a second copy of server state that has to be kept in sync with the
  first, which is what 0030 rules out.
- **Remembering the user in `localStorage`, or in a readable companion
  cookie.** This saves a request, but it's stale the moment a session ends
  elsewhere, and a shared machine shows the last account. It's at most a
  hint, never the source.
- **The user embedded in `index.html` by the server.** This saves the
  first request, and remains possible later as an optimization. The
  current user query stays the source either way.
- **A check in each page's loader.** Forgetting one leaves a page open.
  The layout route protects everything below it.
- **Bare `/login` and `/register` URLs.** These are common, but they'd be
  the first exception to 0035's rule that URLs start with the module.
- **Checking redirect targets by their characters** ("starts with `/`, not
  `//`"). Browsers read `/\example.com` as another site. Only the
  browser's own parser agrees with the browser.
- **Reporting a session's end at each call site.** Every query and
  mutation would need the same handling, and missing one leaves a page
  that silently fails.
- **A timer from `expires_at`.** The idle expiry moves with every request,
  so a client clock can only guess it.
- **A second password field to confirm the first.** This is common, but a
  visible password catches typos without making the user type it twice.

## Consequences

- Every app load asks for the current user before showing a page that
  needs one. The answer is cached for good, so navigation doesn't ask
  again. While logged out, the 401 isn't cached, so the login and
  registration pages ask once per visit.
- The client app requires a login for the learning cards before the
  backend does. That's harmless, and it means the browser tests already
  log in when the cards start requiring a session.
- Clearing the cache on each change of user means refetching after login.
  That's the price of never showing one user's data to another.
- The handler for an ending session couples `src/app/` to the router and
  the query cache. That's the shell's job (0035).
- The backend gains `GET /api/sessions/current` and the session's `ends_at`
  before the alert exists.
- A login or a logout in one tab reaches the app's other tabs at once,
  over a `BroadcastChannel` that carries only the kind of change. Without
  `BroadcastChannel`, a tab learns of it from its next request's 401, as
  before.
