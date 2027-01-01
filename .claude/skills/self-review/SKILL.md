---
name: self-review
description: Review your own branch before pushing it, review fixes
  included. Read the whole diff against this repository's conventions,
  fix what's mechanical, and leave design decisions to the maintainer.
  Use before every push, and before opening or updating a pull request.
---

# Self-review

Your branch is read commit by commit by a maintainer whose time is the
scarcest thing in this project. Every remark below has been made in a
review before; finding it yourself saves a round. AGENTS.md and the ADRs
hold the rules; this checklist says how to look for where a change breaks
them.

## Steps

1. **Read the whole change**, not only the last edit:
   - before the first push: `git log --reverse origin/main..HEAD` and
     `git diff origin/main...HEAD`;
   - for review fixes: `git log --reverse origin/<branch>..HEAD` and
     `git diff origin/<branch>...HEAD`, plus the code those commits touch.
2. **Check every name** the branch adds or changes, as "Names" below says.
   Renames are much of every review.
3. **Go through every section of the checklist**, against the diff and
   the code around it. Note each finding with its `file:line`.
4. **Fix what's mechanical**: a name, a stale comment, a missing test, a
   leftover. Before the pull request is open, fold each fix into the
   commit it belongs to; after, add new commits (AGENTS.md "Commits").
5. **Don't decide design.** When a fix would change how modules connect,
   what a record decides, a public contract, or what a user sees, don't
   make it: describe the options and their trade-offs in the pull request
   description, and leave the choice to the maintainer.
6. **Rewrite the pull request description** to the branch as it is now
   (below), then verify as AGENTS.md asks before pushing.

## Names

You know what each name means, so you can't see what it says to someone who
doesn't. Ask a subagent that doesn't either:

1. **List every name the branch adds or changes**: files, types, functions,
   fields, parameters, columns, the words a record introduces, and locals that
   live longer than a few lines. A word that names two things is listed twice.
2. **Give a subagent only the list**, each name with one line that uses it: a
   call, a read, a query, a response. Add a second line when it's also used
   another way, such as a function that's called and passed as a listener. A
   file's line is the other files in its folder. Never give a declaration, a
   comment or an explanation. Write the list to a file of its own, and start a
   fresh subagent with this prompt:

   ```
   Read <file>, and nothing else: no other file, command or search. It lists
   names from a codebase you don't know, each with a line or two that use it.
   First, say what you take each one to be, in at most 15 words: its kind (a
   function, a flag, an event, a number…), what it holds, does or returns,
   and whose it is. Say "can't tell" when you'd have to look it up before
   using it, with the readings you hesitate between. A wrong guess is as
   useful as a right one. One numbered line per name.
   Then list the names that don't fit together: two words for what seems one
   thing, one word for what seems two, a name that one of its lines
   contradicts, a pair that doesn't match, a file not named like those
   beside it.
   ```

3. **Compare each answer with what the thing is.** Where it's wrong, or can't
   tell, rename, and ask a new subagent about the new names. Change only what
   misled it: a right answer that hedges is no reason to rename, and a longer
   name isn't a clearer one. Check each name in the second list too.
4. **Check the list against AGENTS.md "Names"**, whose rules the subagent
   doesn't know. Search for the words and patterns the code already has.

**A name the maintainer chose stays**: one they gave in a review, or approved
in a list. When the subagent misreads one, leave it, and say so in your reply to
the maintainer, with a candidate.

## Checklist

### Ownership

- **A value lives with whoever decides it.** A service's `Config` holds
  only values `internal/app` maps from the environment. A constant lives
  in the `domain` of the service it belongs to. `internal/app` wires; it
  doesn't choose a service's values.
- **Don't reuse a setting for a different question** because the numbers
  happen to agree (the server's write timeout is not a stream's per-write
  deadline).
- **A module knows only what it must.** A service that publishes a change
  doesn't know how another service delivers it; a format belongs to the
  service that speaks it.
- **Count the places the next one touches.** For a pattern others will
  copy, ask what adding a second service, event or setting changes. A rule
  each user has to repeat belongs in one place that applies it to all.
- **One fact has one owner.** When several sources report the same thing,
  one piece of code decides what it means, and the sources only report it.

### Necessity

- **Every field, parameter and return value has a reader today.** Remove
  anything kept for a future issue; that issue adds it.
- **No abstraction for a single use.** A few short copies are fine; a
  wrapper, interface or helper needs a second user or a real simplification
  to earn its place.

### Indirection

- **No value passed only to be passed on.** If a function holds a
  dependency and also a function that takes it, bind it once.
- **No closures where steps can simply follow each other,** and no loop
  condition that mixes a one-time decision with a loop's exit.
- **One helper per check.** If one side of a rule has a helper and the
  other reads the state inline, give both sides a helper.
- **A trick needs a name.** Code that works for a reason the reader must
  know (a closed channel makes a loop return at once) goes behind a
  function whose name says what it's for, with the reason in its doc.
- **No decision hidden behind a question.** A guard such as `canLeave`
  that ignores something on purpose shows each reason as an early return
  of its own, with its comment.

### Construction and lifecycle

- **A required dependency goes in `New`.** Nothing is half-built after
  `New` returns; no setter finishes it later.
- **A nil dependency is a wiring mistake and panics; a bad configuration
  value is an error** returned from `New`. `env` checks a setting first
  and names the variable; `New`'s check is the guard (AGENTS.md "Adding a
  setting").
- **Choose each callback's context on purpose,** and say why in its doc
  comment: work that follows a committed change may outlive the client;
  work someone is waiting for must stop with them.
- **Follow everything that can stay open or stuck**: shutdown, a client
  that leaves, a write that blocks, a query that stalls, and what each
  holds meanwhile (a goroutine, a connection, a place under a limit).

### State and platforms

- **Every screen that reads changed data handles its new state.** Search
  for every reader of the query, not only the page the change is about: a
  card deleted elsewhere also has an edit page open.
- **A write to a cache survives what's already under way**: a fetch that
  started before it, a next page, a rollback, a change of user.
- **Know the edges of each platform API and library you use**: what it
  ignores, when it gives up, what happens between two of its steps, and
  what it reads or prints beyond its arguments (environment variables,
  files, an error that quotes its input).
- **An error never quotes a secret**, one from a library included.

### Tests

- **A rule about ordering or a race gets an end-to-end test** with the
  real parts, not only a unit test with a fake: the fake proves the
  handler's reaction, not that the rule holds.
- **Each failure path has a test**, the error and the cleanup after it
  (a subscription closed, a place freed).
- **Every rule a record decides has a test**, not only the issue's "Done
  when".
- **A check that something is empty or absent first shows it can catch
  something**: a recorder that hears nothing also passes when it's broken.
- **A test sets apart what it doesn't test.** A test that jumps a clock or
  drops a connection can pass because of another mechanism.

### Text

- **After any rename, the old name is gone everywhere**: code, doc
  comments, tests, ADRs, AGENTS.md, the README and the pull request.
  Search for it.
- **Doc comments describe what the code does now**, wrapped cleanly to 80
  columns.
- **A record and the code agree.** If the work changed what an ADR says,
  edit the record as its status allows (docs/adr/README.md Rules).

### Commits and the pull request

- **Each commit is one feature, complete, and passes
  `make check-commit`** (AGENTS.md "Commits"). Subjects follow the title
  format, at most 64 characters.
- **A commit that changes only Markdown or code comments is a `docs` commit, and
  a `docs` commit changes nothing else.** A reader skips over it on its type, so
  read its diff for anything a tool reads: a directive such as `//nolint`, or
  the API spec's text.
- **A check that reads a new file across the repository's halves has it in
  `scripts/affected.sh`** and in its test's table; otherwise a change to that
  file skips the check (AGENTS.md "Definition of done").
- **The pull request description states the end result**: what the
  branch does and why, how it was verified, the ADRs affected, and
  Follow-ups. Never the history of review rounds ("commits 9 to 11
  rename…").
- **No security finding goes in any GitHub text**, commits included.
  Describe a fix as the rule it enforces, and report the finding in chat.

## References

`.claude/skills/review-pr/references/past-reviews.md` has worked examples
of each kind of finding, from earlier reviews.
