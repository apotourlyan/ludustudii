# 0055. Resources belong to the user who created them

- Status: Accepted
- Date: 2026-12-06
- Tags: back-end, database, security, api

## Context

Accounts and sessions exist ([0046](0046-accounts-and-passwords.md),
[0047](0047-cookie-sessions-and-cross-site-request-protection.md)), and the
client app needs a logged-in user for every page that shows cards
([0054](0054-client-app-authentication.md)). The card routes themselves are
still open. ADR 0047 left them so until a record on ownership: any request,
logged in or not, reads and changes every card.

Cards are the first of the resources a user makes: decks, courses, test
results and study history will follow. Each will need the same answers:
- whose a row is;
- who may see it;
- what someone else's row looks like from outside.

A rule set once now spares every later resource the same decision.

Two constraints shape the answer:
- Users belong to the `identity` service, and cards to `lcards`. Services
  refer to each other's rows by ID only, with no foreign keys across them
  ([0001](0001-single-binary-services-as-packages.md)).
- Nothing is deployed, so no card in any database belongs to anyone worth
  keeping.

## Decision

- **A resource a user creates belongs to that user, and only to them.** Its
  table has `owner_id UUID NOT NULL`: the ID of the user who created it,
  taken from the session, never from the request. Ownership never changes.
  Sharing, if it comes, is a separate decision.
- **No foreign key to `users`** (0001). The session proves the user exists
  when the row is created. When account deletion exists, removing a user's
  resources follows from an event, as 0001 says, not from a cascade.
- **Every query is scoped to the owner in its SQL.**
  - The list filters on `owner_id`.
  - Get, update and delete match `id` and `owner_id` together.
  - Create inserts `owner_id`.

  The handler reads the user's ID from the context (`authn.UserID`) and
  passes it to the store as a parameter, as it passes any other value.
  Stores never read the context themselves. No query loads a row first and
  checks its owner after: the filter is the check.
- **Someone else's resource is `404 not_found`**, exactly as one that
  doesn't exist: same code, same body, same timing class. A 403 would tell
  the caller the ID exists. The same applies to updates and deletes: a PUT
  or DELETE that matches no row of the caller's is a 404.
- **Every route of an owned resource requires a session** (`HandleFunc`).
  Without one, the answer is `401 unauthenticated` (0047). The spec drops
  `security: []` from those operations, and the tests that check the spec
  against the routes cover them as session operations.
- **The owner isn't in the API.** Every resource a user can see is theirs,
  so an `owner_id` field would always be the caller's own ID. It's added
  when something can show another user's resource.
- **Lists stay keyset-paginated on the ID**
  ([0011](0011-canonical-ids-and-keyset-pagination.md)), within the owner's
  rows. An index on `(owner_id, id)` serves the list and its cursor, and lookups
  by `id` keep the primary key.
- **Existing cards are deleted** by the migration that adds `owner_id`, as
  a `NOT NULL` column with no default. Nothing deployed holds cards, and
  there's no owner to give them. The `Down` drops the column and its index
  (0017 restores the schema, not the data).
- **Tests prove the isolation.** Each owned resource's store and API tests
  include a second user. That user can't list, read, update or delete the
  first user's rows, and gets 404 for each, the same as for an ID that
  doesn't exist.

Cards are the first resource to follow this. Each later resource does the
same from its first migration.

## Alternatives considered

- **403 for someone else's resource.** It's more literal, but it confirms
  that the ID exists, and a 404 is enough for a client that only ever asks
  for its own rows.
- **Check the owner in the handler after loading the row.** Two steps where
  one will do, and the check is a line that each new endpoint has to
  remember. In the SQL, a missing filter shows in review next to the query
  it belongs to, and the second-user tests catch it.
- **PostgreSQL row-level security**, with policies that read the user from
  a setting on the connection. The database would enforce it, but every
  request must set the user on a pooled connection inside a transaction.
  The filter becomes invisible in the SQL that the project writes by hand
  so it can be read ([0013](0013-postgresql-with-handwritten-sql.md)), and
  a forgotten setting fails open or closed depending on the policy. That's
  worth revisiting if a resource's queries ever get too many to review.
- **A foreign key from `owner_id` to `users`.** It's integrity the database
  would enforce, but it crosses services, which 0001 rules out. And it ties
  `lcards`' migrations to `identity`'s table, which an extraction would have
  to undo.
- **A nullable `owner_id`, filled in later.** There's no owner to fill in,
  and a nullable column would leave every query to handle rows that belong
  to nobody.
- **Owner in the API now.** It costs a field in every response that no
  client reads.

## Consequences

- The card routes require a session. A client without one gets 401, which
  the client app answers by asking the user to log in again (0054).
- The browser tests' worker accounts each see only their own cards, so
  parallel workers no longer share one list.
- Every local database loses its cards on migrating. Starting over is cheap
  while nothing is deployed.
- Each new owned resource costs:
  - an `owner_id` column and an index;
  - a parameter on each store function;
  - a second-user test per endpoint.

  Nothing enforces the rule automatically: review and the second-user tests
  do.
- Without foreign keys, a deleted user's resources stay until the event
  that removes them exists. There's no account deletion yet, so there's
  nothing to leave behind.
