# 0062. Errors the client app throws carry no user input

- Status: Accepted
- Date: 2026-12-14
- Tags: front-end, observability, security
- Amends: [0057](0057-client-app-error-reports.md) (an error's message and
  stack are sent as thrown)

## Context

[0057](0057-client-app-error-reports.md) decides that an error report never
carries what the user entered. For what the reporter collects itself, that
holds by construction:

- the trail's navigations are route patterns, and their params are IDs;
- its API responses are a method, a path template, a status and a request
  ID, never a body;
- its notifications are messages the app words;
- a report's route is a pattern, and the user and session come from the
  server.

An error's message and stack are different. The reporter sends them as
thrown, cut to their limits in the spec, because they're what makes a
report useful. The reporter can't tell a value the user typed from text the
code wrote. An app error built as `` new Error(`invalid title: ${title}`) ``
would send the title to the server's log, and nothing in the reporter would
notice.

## Decision

- **The reporter sends an error's message and stack as thrown**, cut to
  their limits. It neither scrubs nor drops them.
- **Code in this app keeps user input out of the errors it throws.** An
  error's message says what went wrong in the code's own words, and names a
  value by its kind or its ID, never by what the user typed or searched
  for: no form values, mutation variables, search strings or request
  bodies, as 0057 lists them for the trail.
- A rejection with a value that isn't an Error or a string is named by its
  type, as before, since it may hold anything.

## Alternatives considered

- **Scrubbing messages in the reporter**, such as anything that looks like
  an email address or a quoted value. Input has no shape a pattern finds,
  so scrubbing misses what it doesn't expect and garbles what it doesn't
  need to.
- **Dropping messages and stacks.** Nothing could leak, but a report would
  say only that something failed, and where.
- **Sending an error's name and stack only.** The stack's first line holds
  the message in Chrome, so it would have to be cut out too, and the
  message is usually the most useful part.

## Consequences

- Reports keep the messages and stacks that make them useful.
- The rule is enforced only by this record, AGENTS.md and review: no
  tooling checks what an error's message holds.
- Errors the browser or a library words aren't covered by the rule. Some
  quote the value they were given, as `JSON.parse`'s `SyntaxError` quotes
  the start of its input, and such an error left uncaught sends it.
