# 0082. The error trail records the event stream and each session change

- Status: Accepted
- Date: 2026-12-30
- Tags: front-end, back-end, observability
- Amends: [0057](0057-client-app-error-reports.md) (the trail also carries what
  happens to the event stream, and names each change of session that empties
  it; a report says whether the stream was connected) and
  [0065](0065-card-changes-pushed-over-server-sent-events.md) (the error
  reporter also reads whether the stream is connected)

## Context

An error report carries a trail of what happened before the failure
([0057](0057-client-app-error-reports.md)). Two parts of it say too little.

- **The event stream isn't in it.** What a page shows depends on the stream
  ([0065](0065-card-changes-pushed-over-server-sent-events.md)), but
  `EventSource` doesn't go through the API client, so no listener of the
  reporter's hears it. `EventSource` retries a lost connection every few
  seconds, for as long as it takes, and a trail has 30 entries.
- **A session entry says only `ended` or `changed`.** A change of session
  empties the trail, so its entry is all that's left of what happened. But this
  tab's login and another tab's are both `changed`, an end doesn't say who
  reported it, and a logout leaves nothing, as if the app had just loaded. The
  session client knows all of this
  ([0075](0075-one-client-owns-the-tabs-session.md)).

When the stream says the session ended, the session client hears it at once,
and the reporter empties the trail before anything else runs.

## Decision

This record amends what 0057's reports and their trail carry, and who reads the
stream's status in 0065. The rest of both stays in force.

### The stream

- **A new kind of entry, `stream`, has a `stream_state`:**

  | State | What happened | Recorded |
  |---|---|---|
  | `opened` | The stream opened, the first time or again | each time |
  | `reconnecting` | The connection failed, and `EventSource` is trying again | once until the stream opens |
  | `refused` | The server refused the stream, and the app tries again after its backoff | once until the stream opens |
  | `reopened` | The app took an open stream for dead, closed it and is opening another | each time |

- **Further failed attempts add nothing.** Until the stream opens, the trail
  gains at most one `reconnecting` and one `refused`, however long that takes.
- **A stream that has never opened is no exception**, so a first attempt that
  fails on the network shows too.
- **Only the tab that holds the stream records it.** The other tabs hear of the
  stream through the relay, and record nothing of it.
- **The stream's session ending is a session entry, not a stream one**: `ended`,
  with `event_stream` as its `session_end_source`. A stream entry would be
  emptied with the trail as soon as it was written.
- **`src/app/events/` offers what happens to the stream through a listener**, as
  `src/api/` offers its responses, and `src/app/telemetry/start.ts` listens. The
  events code doesn't know the reporter, and the reporter only records: what the
  app does about the stream stays 0065's.

### The report

- **Each report says whether the stream was connected when the failure
  occurred**, as its tab knew it: `stream_connected`, beside the route. Every
  tab knows, whichever holds the stream (0065), so it doesn't depend on the
  trail, which a renewal empties and later entries push out.
- **The client always sends it**, read when the failure is recorded, not when
  the batch is sent. The server doesn't require it: a tab still running an older
  version doesn't send it.
- **The reporter is handed the value**, as it is the current route, so it
  doesn't know the events code.

### The session

- **Each change that empties the trail leaves one entry that names it**, in
  `session_change`, after the session client's own name for the change:
  `logged_in`, `logged_out`, `ended`, `other_tab_renewed` or
  `other_tab_changed_user`. They replace `ended` and `changed`.
- **An `ended` entry has a `session_end_source`**, who said so: `api_request`,
  `event_stream` or `other_tab`. The other changes have none, since their name
  says which tab made them.
- **The changes that keep the trail record nothing.** The server's answer about
  the user, and a logout's failure, are in the trail as API responses.

### Both

- **No entry carries user input, or a user's or a session's ID.** Each new
  value is one of a fixed list of words
  ([0062](0062-errors-the-client-app-throws-carry-no-user-input.md)).
- **The new fields are named for what they belong to**: every kind of entry
  shares one flat object, where `state` alone wouldn't say whose.
- **The server refuses a value it doesn't know**, as for every other field with
  a list of values.

## Alternatives considered

- **A stream state for the session's end**, `session_ended`. It would survive
  only while a logout waits for its answer, and that answer empties the trail
  too. The session entry says the same, in every tab.
- **One entry for another tab's login**, `other_tab_logged_in`. The session
  client tells a renewal, which keeps the page, from another user's login, which
  reloads it. One name would lose that.
- **Recording the stream's state again when the trail starts over.** It would
  cover a renewal, but not the entries that later ones push out, nor a tab that
  doesn't hold the stream.
- **Every tab records the stream**, from the relay. Each tab's reports would
  show it, but the relay says only connected or disconnected. It would have to
  carry the reason too, for the reporter alone.
- **An entry for each failed attempt.** It would show how often the app tried,
  but an outage of two minutes would push out everything the user did.
- **Counting the attempts in one entry.** An entry would then change after it
  was written, for a number that the time between two entries roughly gives.

## Consequences

- A report shows whether the stream was connected at the failure, in every tab,
  and what a change of session was. A stream that died without an error counts
  as connected until its holder takes it for dead (0065).
- The trail says what happened to the stream only as long as its entries last. A
  renewal by the same user empties the trail and keeps the stream, whose failure
  isn't recorded again until it opens.
- A report from a tab that doesn't hold the stream says whether it was
  connected, but not what happened to it. Nothing marks that tab as one that
  doesn't hold it.
- `EventSource` doesn't say why the server refused, so neither does the entry: a
  401, a 429 and a 503 look alike.
- A stream that keeps opening and failing adds two entries each time, and those
  can push out older ones.
- An `other_tab_changed_user` entry lasts only until the page reloads, so only a
  failure in between reports it.
- A tab still running an older version sends a session entry's change as
  `change`, a field the server now refuses with the whole batch. Its reports
  with such an entry are lost until it reloads.
- Unit tests check which changes make an entry, that further failed attempts
  add none, and that the server refuses unknown values. Nothing but this record
  keeps an ID out of a later kind of entry.
