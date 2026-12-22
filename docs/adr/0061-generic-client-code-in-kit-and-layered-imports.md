# 0061. Generic client code in kit, and layered imports

- Status: Accepted, Amended by
  [0067](0067-the-tabs-session-owned-by-a-client-outside-react.md) (a
  `src/session/` layer between `src/kit/` and `src/api/`)
- Date: 2026-12-14
- Tags: front-end, architecture
- Amends: [0035](0035-client-app-modules-by-user-activity.md) (a `src/kit/`
  layer, and the order the layers import in)

## Context

[0035](0035-client-app-modules-by-user-activity.md) places code that every
module uses in `src/shared/`, which imports from the API layer only
`@/api/http`. It says nothing of what `src/api/` may import, and has no place
for code that the API layer needs too.

The error reporter ([0057](0057-client-app-error-reports.md)) listens to
three events: API responses (`apiResponses` in `src/api/http.ts`), cache
resets for a new session (`sessionReplacements` in `src/api/identity/`) and
error toasts (`errorNotifications` in `src/shared/lib/notify.ts`). Each
keeps its own set of listeners and calls them in a loop, so a listener
that throws stops the listeners after it and throws into the caller: into a
request, a cache reset or a toast. Fixing that once needs one helper that
knows nothing of the app. In
`src/shared/lib/`, two of its users in `src/api/` would import upwards, and
`src/shared/` already imports `@/api/http`, so the two layers would import
each other. In `src/api/`, a helper that has nothing to do with the API
would sit in the API layer, and code that isn't about the API would import
it from there.

## Decision

- **`src/kit/` holds generic code with no knowledge of the app**: helpers
  any program could use, such as a set of listeners. It imports nothing from
  `src/`, and every layer may import it.
- **The layers import downwards only:**
  `src/kit/` ← `src/api/` ← `src/shared/` ← `src/modules/`, `src/app/`,
  `src/routes/`. A layer imports the layers below it, never one above.
  Between the top three, 0035's rules stand: modules don't import each
  other, and only `src/app/` and `src/routes/` import the modules.
- **`src/api/` imports nothing from `src/shared/` or above**: not from
  `src/shared/`, `src/modules/`, `src/app/` or `src/routes/`.
- **Files move lazily.** Generic files already in `src/shared/` stay there
  until a lower layer first needs one; it moves to `src/kit/` then.
- **Lint enforces both rules**, as 0035's boundaries are enforced: a file in
  `src/kit/` that imports from `src/`, or a file in `src/api/` that imports
  from the layers above it, fails `make fe-lint`.

## Alternatives considered

- **The helper in `src/shared/lib/`, imported by `src/api/`.** No new
  folder, but `src/shared/` and `src/api/` would import each other, and the
  API layer would depend on the layer that words its failures.
- **The helper in `src/api/`.** It isn't about the API, and
  `src/shared/lib/notify.ts` would import the API layer for something that
  has nothing to do with requests.
- **A copy in each hook.** Three small loops, each with the same error
  handling to write and keep in step.
- **Moving every generic file in `src/shared/` now.** A larger change with
  no user yet below `src/shared/`; the files move when one needs them.

## Consequences

- Generic code that the API layer needs has one place, and a helper there
  is written and tested once.
- The import order is one rule for every layer, checked by lint rather than
  by review.
- Two folders hold generic code for a while: `src/kit/` and, for what only
  the upper layers use, `src/shared/lib/`. Where a new generic file goes
  depends on its lowest user.
