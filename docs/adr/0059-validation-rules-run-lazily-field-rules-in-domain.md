# 0059. Validation rules run lazily, field rules in domain

- Status: Accepted
- Date: 2026-12-11
- Tags: back-end, api
- Amends: [0058](0058-field-errors-collected-up-to-a-limit.md) (how rules
  are built and run)

## Context

0058 bounds each request's validation: `Validate(limit, rules...)` returns
at most `limit` field errors and stops checking where the limit is reached.
Its rules are functions over an internal collector, and three things about
them have shown up since:

- **They don't stop exactly at the limit.** `Checks(errs...)` takes the
  results of plain checks, which Go evaluates before the call, so every
  plain check of the object in progress runs before the limit is noticed.
  `First` had the same flaw and became lazy (#159); rules should too.
- **Optional values multiply checks.** Each optional check is its own
  function (`EmptyOrUUID7`, `EmptyOrSatisfies`, `NilOrOneOf`,
  `NilOrIntRange`), named so it sorts away from the check it wraps (#155),
  and the next optional value needs another.
- **Where a rule lives isn't clear.** identity and lcards keep each field's
  rule in their `domain` (`ValidateEmail`, `ValidateTitle`), and the
  handler only lists them. telemetry keeps its limits in `domain` and
  builds almost every rule inline in its slice, so the rule for a report's
  route is written twice, and "where is this field's rule" has a different
  answer per service.

## Decision

### Rules are lazy sequences of checks

- **A `validator.Rule` is a sequence of check results that haven't run
  yet** (`iter.Seq[error]`). `Validate(rules...)` pulls them in order, one
  check at a time, and stops pulling when it holds `DefaultMaxErrors`
  errors, so no check after that runs. There's no collector.
- **`Validate` takes only rules.** Its limit is `DefaultMaxErrors`, the
  one every endpoint uses. An endpoint with a reason for another limit, as
  0058 allows, gets its own function when it first needs one, rather than
  every caller passing the default.
- **Rules are named after the Go value they take:**
  - `Field(field, val, check)` binds one check to one value, run when
    pulled, and `FieldOf(check)` builds such a rule for each entry of a
    `Slice` or `Map` of plain values;
  - `Slice(field, s, bounds, check)` and `Map(field, m, bounds, key,
    check)` check their count first, then their entries, keys before
    values, as 0058 decided;
  - `PointerOrNil(field, p, check)` checks the object `p` points to, and
    nothing when it's nil;
  - `All(rules...)` runs rules in order.
- **A nil slice or map is an empty one,** so `Bounds{Min: 0}` already
  accepts an absent list and needs no `SliceOrNil`. Only a pointer needs
  one. A required `Pointer` comes with its first use.
- **Optional values use two check transformers:** `OrNil(check)` makes a
  check accept a nil pointer and `OrEmpty(check)` an empty string, so
  `Field(f("status"), e.Status, validator.OrNil(domain.ValidateStatus))`.
  The special optional checks go. Optional names end in `OrNil` or
  `OrEmpty`, after what they do otherwise.
- **`First(field, val, checks...)`** stays the way to chain checks within
  one value, lazily.

### Domain says what a valid value is, the slice where values are

- **A service's `domain` has one rule per kind of value,** as
  `func(field string, val T) error`, built from `kit/validator`'s checks
  and the domain's limits: `ValidateTitle(field, val string)`,
  `ValidateStatus(field string, val int)`. A rule takes its field, so it
  works with `Field`, `First`, `OrNil` and `OrEmpty`, and one rule serves
  every place its kind of value appears.
- **A slice's `validate` states the request's shape only:** each field's
  path, which fields are optional, lists, maps and nested objects, as rules
  over the domain's rules.
- **`kit/validator` holds checks and combinators,** no rule of a service.

## Alternatives considered

- **Keep 0058's collector and `Checks`.** It works, but the plain checks of
  the object in progress run past the limit, and the collector is state
  that every combinator must remember to consult.
- **JSON Schema names** (`Items`, `Properties`, `NilOrPointer`). They match
  the spec's keywords, but mixed with Go's (`Pointer`), and the function
  takes a Go value.
- **`SliceOrNil` and `MapOrNil`.** A second way to say `Min: 0`.
- **Renaming the special optional checks** (#155: `UUID7OrEmpty`,
  `OneOfOrNil`). It groups each beside its check, but keeps one function
  per check that can be absent.
- **Rules in the slice, domain for limits only** (telemetry today). Fewer
  functions, but a rule used in two places is written twice, and the
  answer to where a rule lives depends on the service.

## Consequences

- Validation stops at exactly `DefaultMaxErrors` checks that failed,
  whatever the request's shape.
- Every combinator must stop when the sequence's consumer stops (`yield`
  returning false), or Go panics; each has a test that stops early.
- Each domain gets a function per kind of value, many used once, and the
  existing domain rules take their field.
- Field rules are tested in their domain, request shape in the handler.
