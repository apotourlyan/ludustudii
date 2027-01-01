# 0080. Card changes are numbered per owner

- Status: Accepted
- Date: 2026-12-30
- Tags: back-end, api, database, architecture
- Amends: [0039](0039-last-write-wins-for-user-edited-resources.md) (a delete
  marks the row, which a job removes later; a card carries the number of its
  last change, though no request depends on it) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (events carry
  their change's number; an opening stream sends the owner's latest number;
  what a client missed is asked for, not replayed from `Last-Event-ID`)

## Context

A change made while a browser's event stream is down never reaches its tabs
(#174). So each opening of the stream makes them fetch everything again,
though usually nothing was missed.

To send only what changed, the server needs two things it doesn't have: an
order of an owner's changes, in which a client can say how far it is, and a
trace of deleted cards, whose rows are gone.

This record is the server's side.
[0081](0081-a-tab-applies-card-changes-in-order.md) is the client app's, which
is built after it.

## Decision

### Numbering the changes

- **The lcards service keeps a counter row per owner.** Every create, update
  and delete takes the next number in its own transaction, and puts it on the
  card and on its event.
- **The number is taken before the card is touched.** The counter's row stays
  locked until the commit, so an owner's changes commit in the order of their
  numbers, and two writes can't deadlock.
- **A write that changes nothing takes no number.** When there's no such card,
  the transaction is rolled back, and the counter with it. So the numbers have
  no gaps, and a client that sees one knows there's a change it hasn't heard of.
- **It's explicit SQL in each store**, like the row timestamps
  ([0016](0016-row-metadata-set-in-store-sql.md)).
- **The API returns a card with its number.** Every answer that reads cards, a
  list, a single card or the changes below, also says in a header the number of
  the owner's latest change, read from the same snapshot as the cards, so the
  answer has every change up to it. The answer to a delete has the card's ID
  and the deletion's number in its body, as its event does.

### Deleting

- **A delete marks the card and gives it the next number.** Every other query
  leaves marked cards out, and the API answers as if they were gone. There's no
  trash and no undo.
- **A periodic job ([0051](0051-background-and-scheduled-jobs.md)) removes
  cards deleted more than 30 days ago.** In the same transaction, it records
  per owner the highest number it removed. It too takes the counter rows first,
  always in the same order, since every instance runs it.

### Asking for the changes

- **A client asks for the changes since a number.** The answer has the cards
  created or updated after it, those deleted after it, each with its ID and its
  deletion's number, as the answer to a delete has them, and the latest change's
  number.
- **It says to reload instead** when the number asked from is below the highest
  one removed, or when too many cards were created, updated or deleted. That's a
  normal answer, not an error, and it has the latest change's number too.
- **It's a background route**
  ([0079](0079-api-middleware-time-limit-and-session-use.md)), since the app
  asks on its own.

### Opening the stream

- **When a stream opens, it gets the number of the owner's latest change.** It's
  published like any other event, to all of the owner's streams. The others
  don't need it, but it's harmless: the number is the owner's.
- **The events service asks lcards for it** through the dispatcher
  ([0066](0066-modules-talk-through-contracts-and-a-dispatcher.md)), after
  subscribing, so a change committed later arrives as an event. If asking
  fails, the stream doesn't open, and the client tries again as after any
  refusal.
- **Nothing relies on it coming before other events.** A client applies changes
  in the order of their numbers, and this number only says whether it's behind.

## Alternatives considered

- **Timestamps instead of a counter.** `updated_at` is when the write's
  transaction started. A change that commits late has a time a client has
  already passed, and is missed.
- **A trigger that takes the number.** No store could forget it, but it can't
  be seen when reading the store. 0016 turned one down for the same reason.
- **A separate table of deleted cards.** Queries on cards could stay as they
  are, but each delete would write to two tables, and asking for changes would
  read both.
- **Replaying events from `Last-Event-ID`.** It needs a log of every event, and
  its position is the stream's. It helps the tab that holds the stream, not one
  that starts, or whose data is from another time.
- **The latest change's number in the body.** A single card's answer is the card
  itself, whose own number is that of its last change.

## Consequences

- Today's client app keeps working with this server. It ignores the header and
  the numbers, and fetches everything at each opening until 0081 is built. It
  takes the new event only as a sign that the stream is alive: the server's
  heartbeat follows a silence, so an event the client didn't hear would delay
  the heartbeat, and the client would take the stream for dead.
- An owner's writes wait for each other, even on different cards.
- A stream opens only if lcards answers too.
- What a user wrote on a deleted card stays in the database for 30 days, and
  until the job reaches it.
- Every new query on cards has to leave out the deleted ones. Only tests check
  that.
- After a database is restored from a backup, numbers are used again, and a
  client that's ahead ignores the changes that have them. So a restore must
  delete all sessions, which empties every client's cache.
- If lcards moves to another origin, it has to expose the header to the app.
- Tests cover, among others: every write moves the counter by one, and one that
  finds no card leaves it; two writes of one owner at once are both returned,
  whichever commits first; no operation returns a deleted card; a number below
  the highest one removed is told to reload.
