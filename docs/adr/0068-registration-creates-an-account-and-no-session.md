# 0068. Registration creates an account and no session

- Status: Accepted, Amended by
  [0075](0075-one-client-owns-the-tabs-session.md) (what this record
  changed in 0067, now archived, is stated there),
  [0079](0079-api-middleware-time-limit-and-session-use.md) (what this record
  changed in 0060, now archived, is stated there)
- Date: 2026-12-23
- Tags: back-end, front-end, security, api
- Amends: [0046](0046-accounts-and-passwords.md) (registering doesn't log
  in, and is refused while logged in),
  [0047](0047-cookie-sessions-and-cross-site-request-protection.md) (only a
  login creates a session, and replaces the one its request carried),
  [0054](0054-client-app-authentication.md) (the client app registers, then
  logs in, and the login page has a reason for a login that failed in
  between),
  [0060](archive/0060-middleware-before-routing-and-per-route.md) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (a
  registration replaces no session) and
  [0067](archive/0067-the-tabs-session-owned-by-a-client-outside-react.md) (a
  registration changes neither the tab's session nor its cache)

## Context

`POST /api/users` does two jobs: it creates an account and logs it in. So it
repeats what a login does with sessions: it creates one, sets the cookie, and
deletes the session its request carried, whoever's it is.

That deletion has a side effect. A browser that is already logged in can
register, and the first account is silently logged out. The client app sends
logged-in visitors away from the registration page, but a request sent
directly gets through, and so does a form left open while another tab logged
in.

[0046](0046-accounts-and-passwords.md) names a registration that never says
an email is taken ("check your inbox") as the design once email can be sent.
Such a registration can't log anyone in: whether it did would tell whether
the email was taken.

## Decision

### The API

- **Registering creates an account and nothing else.** `POST /api/users`
  answers with the user. It creates no session, sets no cookie, and sends no
  `Location`: the new user has no URL of its own, since no endpoint exposes
  users by ID, and `/api/users/current` answers 401 until the login.
- **Logging in is `POST /api/sessions` alone.** It's the only request that
  creates a session, and it still replaces the one its request carried, so a
  token planted before it is worthless after it.
- **Only a visitor who isn't logged in can register.** A registration that
  carries a valid session is refused with 403 `already_logged_in`, and that
  session stays as it was. An expired session, or a cookie no session
  matches, is no session, and doesn't stop a registration.
- **The refusal comes after the per-IP limit and before the body is read.**
  A refused attempt counts against the limit as any other does
  ([0048](0048-request-limits-for-login-and-registration.md)), and the
  answer says nothing about the email or the password sent.

### The client app

- **The register form registers, then logs in with the same values**, and
  shows one action in progress until the next page has loaded. The user
  lands logged in, as before.
- **The registration's mutation only sends its request.** It changes no cache
  and tells the session client nothing. The login's mutation does both, so
  "This tab logged in or registered", in 0067's table, is now a login only.
- **A login that fails after the account was created leads to the login
  page**, with the `redirect` kept and the reason `registered`, whose notice
  says that the account was created and to log in to continue. The notice is
  the report, so there is no toast
  ([0041](0041-feedback-toasts-page-states-and-navigation-progress.md)),
  whatever the failure was. The form never registers again for it: the email
  would be taken.
- **`already_logged_in` isn't shown as an error.** Another tab logged in and
  this one missed it, so the form moves on as after a success. The check of
  the pages behind the login asks who is logged in, even while the tab is
  logged out (0067), and the page opens as that user.

## Alternatives considered

- **Registration that still logs in, and only refuses a logged-in visitor.**
  One request and one hash, but both endpoints keep creating sessions, and
  it has to be undone once registration stops saying that an email is taken.
- **Replacing the session silently, as until now.** A stale form logs
  someone out without saying so.
- **Showing "you're already logged in" on a 403.** A message about a state
  the user can't act on: the page they were going to is open to them.
- **Sending the user to the login page after every registration.** One
  request less in the form, but the user types again what they just typed.
- **A toast for the login that failed.** It would report a failure right
  after a success, next to a page that already says what to do.

## Consequences

- A registration in the client app costs two requests, and hashes the
  password twice: once to store it and once to verify it.
- It counts against login's per-IP limit as well as its own (0048).
- It's also held by login's per-account limit, which counts failed logins for
  an email with no account too. Someone who tries to log in several times
  and then registers that email gets an account, but may have to wait before
  logging in to it.
- When the login fails, the user logs in by hand, once, and isn't told why:
  if the reason persists, such as a rate limit, the login page reports it on
  the next attempt.
- A registration no longer replaces a planted session: it refuses to run
  under one, and the client app moves on as that session's user. Two
  defenses keep a session from being planted (0047): the cookie's `__Host-`
  prefix keeps a subdomain from setting it, and the cross-origin check keeps
  another site from logging the browser in to an account of its own.
- When a registration is refused because another tab logged in, the account
  isn't created, and nothing says so. The user lands in the other tab's
  account, and only the email in the navigation shows it. This is accepted:
  it takes a tab that missed the other's login, and the user can log out and
  register again.
- The refused registration's log records carry the session it came with, as
  any request's do ([0056](0056-the-user-and-session-in-request-logs.md)).
- Registration can later stop saying that an email is taken without changing
  how sessions start.
- Enforced by the API and client tests, the spec and this record.
