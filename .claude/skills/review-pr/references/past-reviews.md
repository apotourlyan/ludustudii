# Past reviews

Findings from earlier reviews, each with the rule it applied and the fix
that was made. They calibrate what counts as a finding: each names a
concrete place, a rule, and a change.

## Names

- **A store's result named after its data.** Three slices declared their
  own `deletedSession`, and one called its result `row`. Rule: store types
  are `<method>Result` and `<method>Params`, and one query's result has
  one name in every slice that runs it. Fix: `deleteSessionResult`.
- **A dependency named after a collection.** `h.sessions.SessionDeleted`
  read as a set of sessions being deleted. Rule: a slice names its
  dependencies by role. Fix: `listener`.
- **A wire type named like the model.** `domain.Card` was the JSON data of
  stream events, and would be taken for the card model. Fix: one type per
  event, named for it (`CardCreatedEventData`).
- **A word that means something else later.** `Key()` for a message's
  name, where a message broker's key is the partition key. Fix:
  `DispatchKey()`.
- **A question that misnames its case.** `IsExpired` for a check that
  must also catch a deleted session. Fix: `IsSessionActive`.
- **Bytes named like a flag.** The encoded `session.ended` was a `[]byte`
  field called `sessionEnded`. Fix: the handlers got a function that ends
  the session's streams, and the bytes stayed where they were encoded.
- **Two words for one thing.** What a service publishes was a "fact" in its
  record and comments, and an `Event` in the dispatcher's API. Rule: one word
  per concept. Fix: event, in the code and the records.
- **A field that doesn't say whose it is.** `change`, `source` and `state`
  stood in the flat object every kind of trail entry shares. Rule: clear
  where it's used. Fix: `session_change`, `session_end_source` and
  `stream_state`.
- **A picture for a state.** The dispatcher's flag was `sealed`, which said
  nothing of what changes: `Check` passing. Rule: a plain word. Fix:
  `checked`, with `mustBeChecked` and `mustNotBeChecked`.
- **A parameter that hid a package.** The validator's `check` parameters hid
  `kit/check`, so a helper existed only to reach it. Fix: `checkFn`.

## Ownership

- **Constants passed through `Config`.** A stream's heartbeat interval
  and retry delay were `Config` fields `internal/app` filled from the
  service's own `domain`. Rule: `Config` holds what `internal/app` maps
  from the environment. Fix: the service reads its constants itself.
- **A setting reused for another question.** The stream's per-write
  deadline came from the server's whole-response write timeout. Fix: a
  constant of the stream's own.
- **A publisher that knew the consumer's format.** lcards encoded its
  events in the event stream's wire format. Fix: lcards publishes plain
  events; the events service maps and encodes them.
- **A rule repeated in every service.** Card queries and mutations each
  checked whether the event stream was connected, and decks would have
  copied it. Fix: each service binds its events once, and the stream's
  process applies the rule to every binding.

## Necessity and indirection

- **A returned value nobody reads.** A session question returned an
  expiry time no caller used. Fix: return only the answer; the issue
  that needs the time adds it.
- **A value passed only to be passed on.** A handler held an `Asker` and
  a function taking an `Asker`. Fix: bind the question once, as a method
  value, and hold only the function.
- **Closures where steps could follow each other.** Each stream write
  wrapped deadline, write and flush in a closure. Fix: a writer whose
  `Write` does the three, then a protocol helper in `kit/sse`.
- **An abstraction rejected for a single use.** A wrapper to dedupe three
  five-line publish blocks: the maintainer kept the duplication.
- **A guard that hid a race.** `canLeave` also ignored a session's end
  while the tab was logging out. Fix: one function with an early return
  per reason.

## Construction and lifecycle

- **A required dependency given by a setter.** A service would have
  existed without the question it can't work without. Fix: take it in
  `New`; register only optional parts afterwards.
- **A callback's context chosen for the wrong kind of work.** Questions
  dropped their asker's cancellation, like events: a stalled database
  query then held a stream's place after its client had left. Fix: an
  answerer gets the asker's context; only event subscribers drop
  cancellation.
- **A refusal that made clients give up for good.** A stream refused at
  shutdown answered 500, and EventSource stops on any non-200. Fix: an
  empty stream (`sse.Reconnect`), so the client reconnects elsewhere.

## State and platforms

- **A page nobody thought of.** A card deleted in another tab showed as
  gone on its page, but not on its open edit page. Fix: both show it.
- **An event undone by a fetch under way.** A next page builds its result
  from the pages it started with, and wrote back the list from before an
  event. Fix: a query fetching when an event lands is marked stale once
  its fetch ends.
- **A backstop that never ran.** A stale time was meant to correct a page
  left open, but a stale query refetches only when something triggers it.
  Fix: the documents say what it covers, and a heartbeat covers the rest.
- **A lock granted after it was given up.** Aborting a Web Lock request
  does nothing once it's granted, so a task could start with nobody to
  stop it. Fix: the callback checks first.
- **A library that read more than its arguments.** pgx also reads `PG*`
  variables, so an error blamed `DB_CONNECTION` for one of them. Fix: the
  error names everything that's read.

## Tests

- **A rule about ordering covered only by a unit test with a fake.** The
  stream's check of its session after subscribing was tested with a fake
  answer. Fix: an API test with a session deleted after authentication,
  answered by identity's real query through the dispatcher.
- **A failure path no test noticed.** With the line that reports a lost
  stream commented out, all 26 tests passed. Fix: a test for a stream that
  drops after it opened.
- **An empty check that proved nothing.** A test found no message on a
  channel through a recorder nothing showed to work. Fix: another test
  asserts that the recorder hears a real one.
- **A timeout that cancelled its own test.** A 1ms statement timeout was
  read back by a statement it could cancel. Fix: a value with room.

## Text

- **A rename left behind in a record.** `dispatch.Asker` became a
  pointer in the code, AGENTS.md and the README, but not in its ADR.
- **A pull request description narrating the review.** It listed review
  rounds and missed what the final branch does. Fix: describe the end
  result.
