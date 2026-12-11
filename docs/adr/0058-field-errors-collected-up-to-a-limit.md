# 0058. Field errors collected up to a limit

- Status: Accepted, Amended by
  [0059](0059-validation-rules-run-lazily-field-rules-in-domain.md) (rules
  run lazily; field rules in domain)
- Date: 2026-12-10
- Tags: back-end, api, security

## Context

A request that fails validation gets a 400 `validation_error` listing every
field error ([0006](0006-central-error-handling.md)), each naming its field
by its path, such as `reports[0].trail[2].message`. A handler's `validate`
runs a check per field and joins the failures, and the response lists them
all.

That's fine for a form with a few fields, but a request with lists is
different. Its number of fields grows with its input, so a small body can
fail thousands of checks and get back a response many times its size. The
body limit bounds the bytes a client sends, not the work and response they
cause. Checking a list's items only when its count is in range helps, but a
body within every count can still fail on every field of every item.

Limiting each list on its own doesn't bound the request: the errors of
sibling fields, and of lists nested in each item, add up outside it. The
limit has to belong to the request. And it should apply to any request, not
only those with lists: a long form may as well report its first ten errors
as all of them.

## Decision

- **A request's validation is a list of rules that
  `validator.Validate(limit, rules...)` runs.** It returns their field
  errors joined, at most `limit` of them, or nil, so handlers don't change.
  The errors are held in a collector internal to `kit/validator`: callers
  pass rules and never see the counting.
- **A `validator.Rule` is built only from the package's functions.**
  `Checks(errs...)` adds plain checks' results, `All(rules...)` runs rules
  in order, and `Items` and `Properties` (lists and maps) and
  `NilOrPointer` (optional objects) check entries with the rule their check
  function returns for each. A rule's body takes the internal collector, so
  code outside the package can't write one that bypasses the limit.
- **Checking stops where the limit is reached.** `All`, `Items`,
  `Properties` and `NilOrPointer` run no further rule and call no further
  check function once it's reached, so a nested object's function isn't
  called at all. Only the plain checks of the call in progress still run,
  and their failures are dropped.
- **Plain checks stay pure functions returning an error,** such as
  `Required` or `MaxLength`. `Checks` takes their results. A check's error
  must hold a `*FieldError`; one that doesn't panics, since recording
  nothing would pass the input the check refused.
- **Lists and maps check their count first, and their entries only when
  it's in range.** A count out of range is the collection's only error.
  `Bounds` gives the fewest and the most entries, a zero meaning no limit.
  Map keys are checked in sorted order, and a key that fails is reported on
  the map's own field, so it never appears in a field's path. Only the
  first is reported: the error doesn't name the key, so the next would
  repeat it.
- **Errors come in the order of the request's fields,** depth first: the
  order a form shows them and a user fixes them, top to bottom, and the
  same for the same request every time.
- **The limit is `validator.DefaultMaxErrors` (50)** unless an endpoint has
  a reason for another, named in its domain. The API description states it
  for validation errors.

## Alternatives considered

- **Report every error.** Simplest, but the work and the response grow with
  the input, which anyone can send.
- **A limit on each list** (`MaxErrors` per collection). It stops a list's
  own checking, but not the request: errors from other fields and nested
  lists add up beyond it, and it only stops between items.
- **Trim the response** in `erresp`. It bounds the response but not the
  work, which has already run.
- **Breadth first**, all of an item's own fields before any nested ones.
  Wider coverage of a batch, but a form's errors would jump across its
  sections, and checks run as nested calls, so it would mean queuing them.
- **Stop at the first error.** Bounded, but a user fixes one field per
  submit.
- **A collector passed to every function that checks a nested object:**
  explicit, but every such function threads it and can misuse it.

## Consequences

- A request's validation does a bounded amount of work and gets a bounded
  response, whatever its shape.
- A request with more errors than the limit reports the first ones; the
  user fixes those and sees the rest on the next submit. The client app
  checks fields itself first ([0038](0038-form-validation-errors.md)), so
  its users rarely see the server's list at all.
- Every service's `validate` becomes a call to `Validate`: telemetry's
  first, identity's and lcards' after.
- Functions that check a nested object return a `Rule`, usually `All` of
  one `Checks` with the object's plain checks, then its lists, maps and
  optional objects. A list of plain values needs a one-line `Checks`
  wrapper for its check function.
- `First` keeps its use within one field, such as a value that must be
  present and short: `validator.Checks(validator.First(...))`.
- Tests: `Validate` stops at its limit, keeping the first errors in order;
  lists and maps check counts first, keys before values, and nothing once
  full; a nested object's function isn't called once the limit is reached.
