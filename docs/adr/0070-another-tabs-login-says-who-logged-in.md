# 0070. Another tab's login says who logged in

- Status: Accepted, Amended by
  [0073](0073-a-401-ends-only-the-session-its-request-was-sent-with.md) (the
  session client can say whether a login came since a given moment, where it
  stored nothing of the logins, and a request sent before a login no longer
  ends the session after it)
- Date: 2026-12-26
- Tags: front-end, architecture, security
- Amends: [0067](0067-the-tabs-session-owned-by-a-client-outside-react.md)
  (the login message and the session client carry the user's ID, another
  tab's login makes the state `logged-in` rather than `unknown`, and the
  listener keeps the page or reloads it, where 0067 has it reset the cache
  and ask the server),
  [0054](0054-client-app-authentication.md) (the channel carries the user's
  ID with a login, not only the kind of change, and another tab's login
  clears the cache only by reloading the page, when the user is another) and
  [0057](0057-client-app-error-reports.md) (the error reporter starts over
  after the same user's login in another tab too, though the cache stays)

## Context

A tab stays where it is when another tab logs in. The session channel tells
it that a login happened, but not whose. Until the server answers who is
logged in, the tab can't tell a renewal, after which everything on screen is
still right, from a login as someone else, after which none of it is.

0067 has the tab reset its cache at once and ask. A mounted page isn't told
that its queries were removed, so it goes on showing the last user's cards,
or, after a renewal, stops following changes. A half-written card stays in
its form and would be saved into the next user's account.

The tab that logged in knows the answer: the login's response names the user.

## Decision

- **The login message carries the user's ID.** The login mutation gives it
  to the session client, which announces it. The logout message stays as it
  is. The channel reaches only this browser's tabs of the app's own origin.
- **The session client passes the ID on and stores nothing.** Its
  `other-tab-logged-in` change carries it, and its state becomes
  `logged-in`, whatever it was. The current user query stays the only source
  of who the user is: the listener only compares the ID with it.
- **The same user as the tab's: the page, the cache and the stream stay as
  they are.** Only the current session is refetched, since the new one ends
  later. A request for it under way is cancelled, as its answer would be the
  last session's.
- **Anyone else, or a tab that knows no user: the tab hides its document and
  reloads it.** It hides the whole document, dialogs and toasts included,
  since the browser shows the old one until the new one arrives. The new
  document asks who is logged in, as any load does.

This tab's own login is unchanged: its mutation clears the cache and writes
the new user (0067).

## Alternatives considered

- **Refreshing the page in place.** Built first, in #229: another tab's login
  refetched the queries on screen, the pages were keyed by the user's ID, and
  the last user's page was hidden until the new user's had loaded. The tab
  still didn't know whose login it was, so most of the code managed that
  time, and each part needed another: hiding the page left its dialogs open,
  and a refetch could fail a load that waited for it. Review found two more
  gaps: a card created before the tab knew the user never reached its list,
  and a second change of session showed the hidden page again.
- **Clearing the cache and mounting the pages again for another user**,
  without a reload. What lives outside the cache and the page, such as
  toasts, dialogs, the stream and requests under way, would each need its own
  handling, and so would whatever is added later. A reload drops it all.
- **Reloading after every login.** Simpler still, but a renewal would lose
  what's typed, and renewing is what the session-ending alert asks for.

## Consequences

- A tab is never in doubt about another tab's login: it keeps everything or
  drops everything, and no state in between needs code.
- A renewal changes nothing on screen, runs no route check or loader, and
  can't replace a form with the error page.
- Another user's login costs each other tab a full load. The new user gets
  the same URL, so a card of the last user's shows "Card not found". If the
  server can't be reached, the browser's own error page shows.
- A login page open in a logged-out tab reloads too, and then goes on to its
  `redirect`.
- After a renewal, the server closes the last session's stream without
  `session.ended` (0065), and `EventSource` reconnects after the 3-second
  delay with the new cookie. Until then the tabs work as disconnected. The
  opening invalidates every binding's key, which brings the changes missed
  meanwhile.
- The error reporter starts over after any login in another tab, the same
  user's included, since its reports are logged with the session of the
  request that sends them (0057). A report after a renewal lacks the steps
  before it.
- The server closes that stream before it stores the new session. A login
  that takes longer than the delay to finish has the reconnection refused
  with a 401, and the stream then opens after the backoff, 30 seconds.
- A request sent with the last session's cookie can answer 401 after the
  login. The tab is `logged-in`, so it takes that for the session's end,
  leaves for the login page and tells the other tabs, the one that logged in
  included. The new session is still there: opening a page behind the login
  finds it. 0067's `unknown` state ignored such an answer until the server
  had said who was logged in. The tab that logs in never had that
  protection: its state is `logged-in` from its login on.
- A reload starts the fake backend over, so another user's login is tested
  end to end, against the real server. The same user's is tested against the
  fake too.
