# AGENTS.md

Use `README.md` for the stack, layout, API conventions, configuration and Make
targets. Before changing an area, read its relevant section. This file adds the
repository-specific guidance that helps you make changes consistently.

Run Make commands from the repository root. Unless prefixed with `backend/`,
backend source paths and `PKG` values below are relative to `backend/`.

## Definition of done

- Every commit must pass `make check-commit`, which runs the static checks and
  unit tests the commit's files need. Verify each once, before pushing, with
  `git rebase -x 'make check-commit' origin/main` (see "Commits").
- Then run `make check-branch` once, before each push: it runs every suite the
  branch's files need, the end-to-end tests included. For review fixes, compare
  with the pushed branch instead: `make check-branch BASE=origin/<branch>`. A
  commit inside the branch can break an integration or end-to-end test that only
  this run finds ([ADR 0071](docs/adr/0071-only-the-checks-a-change-needs.md)).
- `scripts/affected.sh` maps files to checks. When a check starts reading a file
  of the other half of the repository, or of the root, add the file to the
  script and to its test's table (`scripts/affected-test.sh`).
- The integration and end-to-end tests need `DB_TEST_CONNECTION` (set in the
  devcontainer).
- `make check`, `check-commit` and `check-branch` wait while another clone on
  the machine runs its tests, and say so; let them wait. Run them rather than
  their suites on their own, which don't wait and slow the other clone's tests
  until they time out.
- Before each push, review fixes included, run the self-review skill
  (`.claude/skills/self-review`) on the branch, and fix what it finds
  before verifying.
- On a pull request, CI runs the checks its files need, as parallel jobs,
  whatever the commits' types, and on `main` it runs everything
  (`.github/workflows/ci.yml`). A failing CI run means the change isn't done.
- While iterating, use focused tests, for example:

  ```sh
  make be-test-unit PKG=./internal/services/lcards/... RUN='TestHandler_Handle'
  ```

  Use the same `PKG` and `RUN` options with `be-test-integration`.
- Keep the OpenAPI spec, code and tests together in the same change.

## Git workflow

- Never commit to `main` directly. Create a branch with a short, descriptive
  name (for example `feat/decks`), commit there, and push the branch.
- After pushing, open a pull request against `main`
  (`gh pr create --base main`) with a title in the form `type: summary`
  (types: `feat`, `fix`, `refactor`, `test`, `docs`, `build`, `ci`, `dev`)
  and a body that follows `.github/pull_request_template.md`
  (`gh pr create --body` skips the template). Then stop.
- CI (`.github/workflows/pr-title.yml`) enforces the title format: a listed
  type, no scope, one space after the colon, a summary starting with a
  lowercase letter or a digit, no trailing period, and at most 64 characters
  so the squash-merge subject with ` (#N)` stays within 72. Check a title
  locally with `PR_TITLE='type: summary' make pr-title-check`.
- Fixes requested in review go on the same branch as new commits; the pull
  request updates automatically.
- A pull request can be reviewed with the review-pr skill
  (`.claude/skills/review-pr`), which reports and never changes anything on
  GitHub.
- Never merge, approve, enable auto-merge, or rebase onto `main` and
  force-push. The maintainer reviews and squash-merges.
- When asked to resolve a pull request's conflicts with `main`, merge
  `origin/main` into the branch (`git fetch origin main`,
  `git merge origin/main`), resolve the conflicts in that merge commit, and push
  it as a new commit. Never rebase a pushed branch onto `main`: it rewrites
  commits already reviewed and needs a force-push, and the squash-merge folds
  the merge commit away anyway. Verify the merge commit with one
  `make check-branch` before pushing it, not with `git rebase -x`, which drops
  merge commits and checks something other than what's pushed.
- Commits are authored by the maintainer only. Don't add `Co-authored-by`
  trailers, "Generated with" lines, or any other agent attribution to commit
  messages, pull request text, issues or issue comments.

## Commits

A pull request is reviewed commit by commit, so split it into commits a
reader can follow in order, one feature at a time.

- **One feature per commit.** An endpoint is a commit; each behavior added
  to it afterwards (a limit, a side effect, a new rule) is the next one.
- **Shared code arrives with its first use.** A kit package, a helper, an
  error code, a middleware or a `testkit` helper goes in the first commit
  that uses it, with only what that commit needs. Never add code that
  nothing in the same commit uses.
- **A feature's commit is complete**: its code, its tests, its spec changes
  with the regenerated bundle and client types, its configuration and the
  dev and test values for it, and its lint rules.
- **Separate commits for what reads on its own**: ADRs first, a migration
  just before the commit that uses it, README and AGENTS.md last, and
  mechanical changes (formatting, a dependency update not tied to a
  feature). A review fix that changes a record goes on as a new commit of
  its own (see `docs/adr/README.md`, Rules).
- **Subjects use the pull request title format**: `type: summary`, with a
  type from "Git workflow" and the same rules, such as a lowercase start and
  no trailing period. The body, when there is one, says why.
- **A commit that changes only Markdown or code comments has the type `docs`,
  and a `docs` commit changes nothing else.** Readers skim such a commit on its
  type, so nothing that runs may hide in one; the checks go by the files, not
  the type. A comment that a tool reads, such as `//go:build`, `//go:embed`,
  `//nolint`, `oxlint-disable` or `@ts-expect-error`, is code, and so is the API
  spec's text, which is built into the bundle.
- **Every commit passes `make check-commit`.** Verify each commit once, before
  pushing it. For the first push, run
  `git rebase -x 'make check-commit' origin/main`, which checks every commit of
  the branch by its files. For later pushes, such as review fixes, run it from
  the pushed branch instead
  (`git rebase -x 'make check-commit' origin/<branch>`), so only the new commits
  are checked; the pushed ones were checked before and haven't changed.
  `make check-branch` follows, once per push. A merge of `main` into the branch
  needs only `make check-branch`; see "Git workflow". Don't also run any of
  them, or `make check`, after each commit while working; use focused tests for
  that (see "Definition of done").
- **No fixup commits before review.** Fold a fix into the commit it belongs
  to while the branch is still yours. Once the pull request is open, fixes
  requested in review go on as new commits (see "Git workflow").
- **Keep commits readable in one sitting.** When one grows past a few
  hundred lines of non-test code, look for a feature boundary to split it
  at.

## Issues

- Findings outside the scope of the current task (from review or noticed
  while working) become issues, not changes in the current pull request.
  File only concrete, verified problems with file and line pointers; put
  ideas and speculation in the pull request description instead. Security
  findings are the exception; see the last rule.
- Before creating an issue, search for duplicates
  (`gh issue list --state all --search '<keywords>'`).
- Create issues with `gh issue create` and a body that follows the fields of
  `.github/ISSUE_TEMPLATE/follow-up.yml` (`### Found in`, `### Problem`,
  `### Suggested fix`, `### Done when`), and exactly one label. Title the
  issue `type: summary`, using the commit type from "Git workflow" that the
  fix will use.
- Each label maps to commit types. Where a label has several, pick the one
  that matches the type of work:
  - `bug` (doesn't work, should be fixed): `fix`;
  - `feat` (new feature or feature enhancement): `feat`;
  - `debt` (works, should be refactored): `refactor`, or `test` for test
    code;
  - `docs` (new docs or doc amendments): `docs`;
  - `tools` (new tooling or tool enhancement): `build`, `ci` or `dev`.
- List the issues you created under "Follow-ups" in the pull request
  description, one per line as `- <label>: #N` (for example `- bug: #4`).
  GitHub shows the title and state next to the reference, so don't repeat
  the title or add a summary.
- On an issue you were asked to fix, you may comment with findings, such as
  a different root cause, a scope change or a split-off follow-up. Don't
  edit its title or body; the maintainer owns the description.
- You may edit and comment on issues you created in the current task. Never
  edit or comment on any other issue.
- Never close an issue. Issues close only when a pull request that says
  `Fixes #N` is merged. If an issue you created turns out to be wrong or a
  duplicate, comment why and leave it to the maintainer.
- When asked to fix issue N:
  - read it with `gh issue view N`;
  - pick the commit type for the work from the label mapping above, and use
    it for the branch `<type>/N-short-name` and the pull request title
    `<type>: summary`;
  - put `Fixes #N` in the pull request description.
- Never put security vulnerabilities you find, suspected or confirmed, in
  any GitHub text: issues, pull requests, comments or commit messages.
  Report them to the maintainer in chat instead.

## Names

- **One word per concept, everywhere**: code, database, API, records and docs.
  Before inventing a word, search for the one already used. Two different things
  never share a word, nor does a name take one that will mean something else
  later, as "key" does in a message broker.
- **Clear where it's used**, without its comment or its declaration. A field in
  a flat object says whose it is (`session_change`, not `change`), and a method
  says what it does and returns (`ListChanges`, not `Since`).
- **Exactly what the thing is or does now.** A function that locks counters
  isn't `lockOwners`. A type or a dependency is named for its role, not its
  shape or its type, and a state after the public step that changes it.
- **Not like another kind of thing**: a function doesn't read as a flag or an
  event, nor bytes as a state.
- **A plain word**, not a picture or the way it's built: `checked`, not
  `sealed`.
- **Not hiding another name** its code needs: a parameter `check` hides the
  package `kit/check`.
- **Like its neighbors.** Find the closest equivalent and match it, and make
  names that work as a pair mirror each other (`openStream`, `closeStream`).
  The code's patterns:
  - a store method's `<method>Params` and `<method>Result`, the latter in every
    slice that runs the query, and a query's file and variable
    (`lock_counters.sql`, `lockCountersSQL`);
  - `to<Target>` for a function that maps one type to another (`toParams`,
    `toEvent`, `toResp`);
  - `Config`, held as `cfg`, for what a constructor is configured with;
  - in the client app, `handle<Event>` for a function that handles an event,
    `on<Event>` for the prop that takes one, and, as the exception to the rule
    above, the bare event in a `Handlers` object (`opened`, `refused`);
  - in `frontend/src/api/<svc>/`, a file named for what it holds, without the
    service (`queries.ts`, `events.ts`).

A task that adds names others will depend on (tables and columns, API paths,
fields and headers, events, environment variables, exported types, packages, the
words of a new record) lists them for the maintainer before the code is written,
as part of its plan when it has one: each with what it is, and another candidate
where you hesitated. If the maintainer isn't there to answer, go on, and put the
list in the pull request's description. Say in the pull request's description
which names the maintainer chose.

## Test file naming

- Unit tests use `<name>_test.go` with `//go:build unit`.
- Integration tests use `<name>_integration_test.go` with
  `//go:build integration`.
- Service API tests are the exception: keep `api_test.go` with
  `//go:build integration`.
- Each test package's `TestMain` goes in `main_test.go` with
  `//go:build unit || integration`, its only `TestMain` (see "Adding an
  endpoint", step 6).

Keep the build tags: filenames identify the test scope, while tags select
the suite that Make runs. `make check` fails when a name and tag disagree.

## Adding an endpoint

Follow the structure in `internal/services/lcards`, using `lcards/create` as
the reference slice.

1. Spec first: add or extend a file in `backend/apispec/paths/`, reusing
   `components/` for schemas, parameters and responses. Run
   `make be-api-bundle`. Learning material's paths live under `/api/library/`,
   mirroring the client app's `/library` routes; identity's stay at the top
   level. Operations require a session by default; one that doesn't declares
   `security: []`. An operation that uses a session when one is present but
   doesn't need it declares `security: [{}, {sessionCookie: []}]` (logout), and
   counts as open. Go binding can't tell an absent string from an empty one,
   so a request schema marks a field `required`, or a string `minLength: 1`,
   only where the handler rejects its absence or emptiness.
2. Schema changes: `make db-migration-new NAME=<verb_noun>`. Write both `Up` and
   `Down`. Mirror input limits as `CHECK` constraints.
3. Shared rules, limits and constants go in `<svc>/domain/`. The domain
   has one validation rule per kind of value, as
   `func(field string, val T) error`, built from `kit/validator`'s checks
   and the domain's limits, such as `ValidateTitle(field, val string)` or
   `ValidateStatus(field string, val int)`: one rule serves every place its
   kind of value appears, and its tests (boundaries, codes) go beside it
   (ADR
   [0059](docs/adr/0059-validation-rules-run-lazily-field-rules-in-domain.md)).
   The slice's `validate` states only the request's shape: each field's
   path, which fields are optional, lists, maps and nested objects, as
   `validator.Validate` over `Field`, `Slice`, `Map`, `Pointer`,
   `PointerOrNil` and `All` rules over the domain's rules, with
   `validator.OrNil` or `validator.OrEmpty` for an optional value. Binding
   doesn't check that a value is there: a required query parameter binds to
   a pointer, which `Pointer` checks. `kit/validator` holds
   `kit/check`'s checks with a field and a code, and combinators, no rule
   of a service.
4. One subpackage per endpoint. `handler.go` is always there; other files
   come as the endpoint needs them: `store.go` when it reads or writes the
   database, and a file per concern a handler splits out (`clienterrors`' has
   `limits.go`, `log.go` and `validation.go`, and no store). The handler binds,
   sanitizes, validates, then calls the store through a small interface.
   Each store query lives in `<slice>/<name>.sql` with a placeholder header
   comment and is embedded with `//go:embed`; no inline SQL strings in stores.
   An endpoint on a resource a user owns (ADR 0055) takes the owner from
   `authn.UserID` in the handler and filters on `owner_id` in every query;
   someone else's row is not found. Its store and API tests include a second
   user. An endpoint that changes such a resource publishes an event from its
   service's contract once the change is stored, and only when a row
   changed, as `lcards`' `create`, `update` and `remove` do (ADRs 0065 and
   0066). The events service subscribes to it and maps it to a stream
   event: the stream event's data type goes in `events/domain/`, its data
   schema, named after the stream event, in the spec, and its API test
   opens a stream (`testkit.OpenStream`).
5. Register each route in the service's `RegisterRoutes` method in
   `<svc>/routes.go`: build the handler from the service's dependencies and
   call one of three registrations on the `*httpkit.Router` it receives, one
   call per method and path:
   - `router.HandleFunc("METHOD path", h.Handle)` runs the router's `Routes`
     middleware: it requires a session and extends it. Use it for a
     request that's the user's activity, which is most routes.
   - `router.HandleBackgroundFunc` runs `BackgroundRoutes`: it requires a
     session without extending it. Use it for a request the app makes on
     its own, such as the event stream or the card changes.
   - `router.HandlePublicFunc` runs `PublicRoutes`: it's open to anonymous
     requests, matching `security: []` in the spec, or
     `[{}, {sessionCookie: []}]` when it uses a session that's present.

   Each is a complete list in `api.New`, in order, and the route's own
   middleware follows it
   ([ADR 0079](docs/adr/0079-api-middleware-time-limit-and-session-use.md)). A
   step every kind runs goes in all three. All three start with the request's
   time limit. A handler that has to outlive it, as the event stream's does,
   calls `httpkit.ClearTimeout(ctx)` once the work the limit is for is done,
   and returns its error; whatever it waits on after that needs a limit of its
   own.

   A background route's spec operation still marks `sessionCookie`, like any
   route that requires a session. Always include the method; GET also serves
   HEAD. The router turns its mux's 404 and 405 (with its `Allow`) into the JSON
   error shape. Middleware of the route's own, such as a body limit below the
   server-wide one, goes after the handler
   (`router.HandlePublicFunc(path, h.Handle, httpkit.BodyLimit(n))`), not in the
   handler. Middleware that can fail is `httpkit.RouteMiddleware` and returns
   its error; it never takes the error handler (ADR 0079). A new endpoint
   dependency goes in the service's `Service` and `New` (see "Service
   structure"), not in `RegisterRoutes`' signature.
6. Test each layer using the existing patterns:
   - `handler_test.go` (`//go:build unit`): isolate binding, validation and
     store behavior using the existing function fields and interfaces.
   - `store_integration_test.go` (`//go:build integration`): real SQL against a
     `testkit` database. No store mocks or store unit tests.
   - `api_test.go` in the service package (`//go:build integration`): mount the
     API surface alone
     (`pipeline.New(log, onError, apitest.New(t, db, onError))`) and drive it
     through `testkit.Do`, which validates every response against the spec.
   - Every test package, a new slice's included, needs a `main_test.go`
     with its `TestMain`: `os.Exit(testkit.Run(m))` when it has
     integration tests, `os.Exit(leakcheck.Run(m))` otherwise. Its tests
     fail when they leave goroutines running; shut down and wait for what
     a test starts rather than adding a goleak ignore. `make check` fails
     when the file is missing or its `TestMain` is anything else.
   - When changing validation or normalization rules, extend the domain unit
     tests and the sanitizer/validator fuzz contracts beside them, in
     `<svc>/domain/` (`sanitizer_domain_test.go`).
7. Client app: if it calls the endpoint, run `make fe-api-types`, then add or
   update the handler and store rules in `frontend/src/api/<svc>/fake/`,
   with only what the client app's flows depend on
   ([ADR 0032](docs/adr/0032-stateful-fake-backend-with-msw.md)). This can
   follow step 1, so UI work can start before the server side exists.
   `make fe-typecheck` fails when a fake handler no longer matches
   the spec; behavior mismatches need checking by hand. A fake handler
   that changes a resource a user owns publishes the stream event the
   server would, to the events fake's store, once the change is stored,
   as the card fake does; the client app applies the event to its cache
   through the service's binding (see "Binding a service's events to the
   stream").

## Binding a service's events to the stream

The client app's event stream knows no service: each service binds its
events to it in one place
([ADR 0065](docs/adr/0065-card-changes-pushed-over-server-sent-events.md)),
as `lcards` does. A service's events take:

- **numbered changes**, from its server: each event, and each answer that
  reads or changes the service's data, carries a change's number ([ADR
  0080](docs/adr/0080-card-changes-are-numbered-per-owner.md));
- **its binding**, in `frontend/src/api/<svc>/`, exported from its index:
  `defineStreamBinding<E>` over the service's own union of its events,
  each a name and its data schema from `schema.gen.ts` (`lcardsStream` in
  `events.ts`), with:
  - `service`, its name, and `queryKey`, its queries' root key, which is in
    `keys.ts`;
  - `names`, every name of `E`, and `latestChangeName`, the one that only
    tells the latest change's number;
  - `handle`, which applies each event to the cache, by ID. It runs again with
    the same event after a fetch that was under way, so it must be safe to run
    twice;
  - `getChanges`, which asks the server for the changes since a number, and
    gives them as the service's own events;
- **its queries' requests in `trackRead`**, which reads the number of each
  answer (`queries.ts`);
- **one entry** in the list of bindings, `streamBindings` in
  `frontend/src/app/events/bindings.ts`;
- **the handler's unit tests**, beside it, through the binding
  (`events.test.ts`).

Nothing else changes: the stream listens to the bindings' names, the relay
carries their events, every tab applies each binding's changes in the order of
their numbers and asks for those it missed ([ADR
0081](docs/adr/0081-a-tab-applies-card-changes-in-order.md)), and the query
client sets each key's stale time and refetch on focus while the stream is
connected. An opening invalidates nothing.

A mutation that succeeds applies the server's answer as the event its change
causes, with its number, through `applyOwnChange`
(`frontend/src/api/events/changes.ts`), and only if the user is still the one
who sent the request, which the session client says
(`sessionClient.watchForUserChange()` in `onMutate`), as `lcards`'
`mutations.ts` does. Its `onSuccess` awaits it, so the mutation stays pending
while the tab catches up. A 404 that says the resource was deleted has no
number, so it isn't an event: it's written at once through `applyWrite`
(`frontend/src/api/events/cache.ts`), as `markDeleted` does for a card. A
deletion is a mark in the resource's detail, `DELETED_CARD` for a card, never
the detail's removal or invalidation.
Anything that does invalidate goes through `invalidateKey`
(`frontend/src/api/invalidate.ts`), which lets a fetch under way finish; lint
checks it ([ADR
0072](docs/adr/0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)).
Nothing in `frontend/src/api/` reads whether the stream is connected.

## Adding a client app page

Follow `README.md` (Client app → Where a new file goes) and the `library`
module. A page that needs a logged-in user has its route under
`frontend/src/routes/_authenticated/<module>/`, whose layout route redirects a
logged-out visitor to the login page
([ADR 0054](docs/adr/0054-client-app-authentication.md)). A page open to
anyone, like login, has its route outside it, in
`frontend/src/routes/<module>/`.

## Client app forms

Follow the card form (`src/modules/library/`) and the login form
(`src/modules/account/`), and ADRs 0038, 0042 and 0053.

- **Name a form's parts after the form**: its files (`<form>-context.ts`,
  `<form>-hook.ts`, `<form>.state.ts`, `<form>-email-field.tsx`), its
  components and hooks (`LoginFormEmailField`, `useLoginFormFieldBinding`)
  and its model's exports (`loginFailure`, `loginFieldDisplay`).
- **Each form owns its model**: its fields with their limits and checks
  (`<form>-fields.ts`), their labels and wording
  (`<form>-field-message.ts`), its failure wording
  (`<form>-error-message.ts`, once it has failure codes of its own to
  word), and what its fields show and its failures mean
  (`<form>-form.ts`). Two forms don't share these, even when they
  look alike today: forms change apart, and a shared rule would change
  both. A rule that isn't any one form's, such as the wording of a
  failure every request can get or where a redirect leads, goes to
  `src/shared/lib/`.
- **A field's label comes from the model,** which also words its errors,
  so the label is written once.
- **Keep the submit button enabled until a submit is in progress.**
  Pressing it with invalid fields shows their errors and moves the focus to
  the first one; a disabled button can't say what's wrong.
- **In-progress labels end with an ellipsis character** ("Logging in…"),
  not three periods.
- **Report a failure only through `errorMessage` and `useErrorToast`.**
  `errorMessage` has nothing to say for a session that ended (401
  unauthenticated), so a call site that reports through them stays quiet
  about it without checking: the session's listener reports it
  (ADR 0054, 0075).
- **Test a form at three levels**: its state (`<form>.state.test.tsx`), its
  view (`<form>.view.test.tsx`), and the composed form against the fake
  backend (`<form>.test.tsx`), which covers focus after a failed submit and
  how its toasts behave.

## Client app processes

ADR 0042's split, rules in `model/` and a component as a state hook and a
view, is for components. A process the app shell starts with no page of its
own, such as the error reporter in `src/app/telemetry/` and the event
stream in `src/app/events/`, groups its code by the steps of its work
instead: one file per step, which reads as a unit, with its unit tests
beside it (`model/failure.ts`, `fit.ts`, `batch.ts` and `trail.ts`;
`relay.ts`, `connection.ts`, `backoff.ts`, `follow.ts` and `catch-up.ts`),
rather than one small file per helper. A step that a unit test can't run alone
is covered by an integration test instead: holding the event stream and
handing it over between tabs by `tests/integration/event-stream.spec.ts`.

## Client app errors

An error the app throws carries no user input in its message: no form
values, mutation variables, search strings or request bodies. Name a value
by its kind or its ID instead. The error reporter sends an error's message
and stack as thrown, and can't tell input from the code's own text
([ADR 0062](docs/adr/0062-errors-the-client-app-throws-carry-no-user-input.md)).

## Service structure

Every service package has two files besides its subpackages, and a file for
each other role it has: `jobs.go` when it has jobs, and `publishes.go`,
`subscribes.go`, `answers.go` and `asks.go` when it talks to other services
(see below). `identity` and `lcards` both follow it:

- `service.go`: the package doc, `Service` holding the service's built
  dependencies (the database, a hasher, a policy) in unexported fields, and
  `New` building them. `New` takes `db *sql.DB` first when the service has
  a store, then what other parts of the app give it (the logger, or the
  dispatcher's role it sends with, see below), and last a `Config` when it
  has configuration, holding only values mapped from the environment. It
  returns `(*Service, error)` when it takes a `Config` or construction can
  fail, and `*Service` otherwise:
  `lcards`' and `identity`'s `New(db *sql.DB, events dispatch.Publisher,
  cfg Config) (*Service, error)`,
  `telemetry`'s `New(log *slog.Logger, cfg Config) (*Service, error)` and
  `events`' `New(log *slog.Logger, asker *dispatch.Asker,
  cfg Config) (*Service, error)`. A nil dependency is a wiring mistake
  and panics, even in a `New` that returns an error; a `Config` value that
  can't be used is reported as an error. That is the guard: `env` checks
  each value first, when it loads it (see "Adding a setting").
- `routes.go`: only `func (s *Service) RegisterRoutes(router *httpkit.Router)`,
  with the endpoint list in its doc comment.

A service that has jobs declares them in a third file, `jobs.go`, next to
`routes.go`: only `func (s *Service) PeriodicJobs() []jobs.Periodic`
(`kit/jobs`), with the job list in its doc comment. Each job's handler lives
in a slice like an endpoint's, with its own `handler.go` and `store.go`, and
`internal/app` passes the jobs to `jobs.NewRunner` (`internal/jobs`), which
runs them. Services never import `internal/jobs`
([ADR 0051](docs/adr/0051-background-and-scheduled-jobs.md)).

Services talk to each other only through contracts and the dispatcher,
`kit/dispatch`
([ADR 0066](docs/adr/0066-modules-talk-through-contracts-and-a-dispatcher.md)),
and hold no reference to each other:

- **A service's contract**, `<svc>/contract/`, holds what it offers the
  others, as plain types: the events it publishes, named in the past tense
  (`SessionDeleted`), and the questions it answers (`IsSessionActive`),
  each answered by a `<Question>Answer` (`IsSessionActiveAnswer`). Each
  event and question names itself with a `DispatchKey` method, with a value
  receiver, returning `"<service>.<name>"` in snake case
  (`identity.session_deleted`): the dispatcher knows it by that key, which
  is unique across services and never changes once published. A contract
  imports nothing from `internal/services`, its own service included.
- **A service imports another only through its contract**, from its tests
  too. depguard checks both rules in `make check`, with a rule per service
  in `backend/.golangci.yml`: a new service adds its own beside the
  others'.
- **Each role is a file** next to `routes.go`, holding only that method on
  `*Service`, with the list of its events or questions in its doc comment,
  each with whose it is:
  - `publishes.go`: `Publishes() []dispatch.Event`, the events it publishes,
    from its own contract (`dispatch.EventOf[contract.SessionDeleted]()`);
  - `subscribes.go`: `Subscribes() []dispatch.Subscription`, each event it
    subscribes to bound to a handler (`dispatch.On(h.Handle)`);
  - `answers.go`: `Answers() []dispatch.Answer`, each question it answers
    bound to a handler, with the limit of each answer
    (`dispatch.Answering(h.Handle, s.operationTimeout)`);
  - `asks.go`: `Asks() []dispatch.Question`, the questions it asks
    (`dispatch.QuestionOf[Q, A]()`).

  A handler lives in a slice like an endpoint's, with its `handler.go`, and
  its `store.go` when it reads the database (`events/sessiondeleted`,
  `identity/sessionactive`).
- **A service takes the role it sends with in `New`**, before its
  `Config`: `dispatch.Publisher` to publish, `*dispatch.Asker` to ask, never
  the `*dispatch.Dispatcher`, which only `internal/app` and the test wiring
  hold. A service that only receives takes neither. A slice declares its
  own small interface to publish through
  (`Publish(ctx, event dispatch.Keyed)`), as it does for its store. A
  service that asks takes a `*dispatch.Asker` (`d.Asker()`) in `New` and
  binds each question once, as a method value of `Ask`
  (`asker.Ask[contract.IsSessionActive, contract.IsSessionActiveAnswer]`),
  and passes the function to the slice that asks it, which holds only the
  function.
- **An event is published once the change is committed**, with the
  request's context: the dispatcher drops its cancellation, calls each
  subscriber in the publisher's goroutine, and logs a subscriber's error or
  panic, so a subscriber can't fail the request. A subscriber returns its
  error rather than logging it, and is idempotent (say why in its doc
  comment). An answerer gets the asker's context with the answer's limit, so
  it stops when its asker has gone or its time runs out, and the asker
  handles its error.

`app.Run` builds each service, mapping env values into its `Config`, and
the dispatcher (`dispatch.New(log)`) before the services that take a role
of it. Once the services are built, it registers their roles,
`RegisterEvents`, `RegisterSubscriptions`, `RegisterAnswers` and
`RegisterQuestions`, each with the services that have it, and calls
`Check`, whose failure stops the start, and which logs the graph.
Publishing or asking anything no service declared, or before `Check`,
panics. It then passes the built services to `api.New` in
`internal/app/api/api.go`, which only calls their `RegisterRoutes`. A new
service adds a parameter there and a field in `parts`
(`internal/app/handler.go`), and builds and registers in `apitest.Build`
(`internal/testkit/apitest`) as in `app.Run`, so the service API tests mount
it and check the graph. A test that builds a service itself builds it on
the dispatcher it passes in `apitest.Services`.

Where a service's code goes:

- Business rules and limits go in `<svc>/domain/`, a validation rule per
  kind of value among them, `func(field string, val T) error`, built from
  `kit/validator`'s checks and the domain's limits (see "Adding an
  endpoint", step 3).
- A slice's `validate` states only the request's shape (fields' paths,
  optional fields, lists, maps, nested objects), as rules over the
  domain's rules.
- SQL goes only in the endpoint's store (`<slice>/` with embedded `.sql`
  files), even when two endpoints write the same table.
- Generic code with no service knowledge goes in `kit/`.
- A generic check of a value, of a range, a text or any other, goes in
  `kit/check`, with its sentinel error, and in no other package. It is a
  `func(T) error` that says only what is wrong with the value, and a text
  check never quotes the text, which can be a password. Its caller adds the
  name: `env` the variable's, a constructor the parameter's, with
  `check.Value`, and `kit/validator` the field and the code. A generic check
  goes in `kit/check` even with a single user, with what's specific to that
  user as its parameter, as a job name's pattern is in
  `check.Matches(namePattern)`. Only a check that can't be split that way,
  such as `env`'s `postgresURL`, stays in its user's file. A service's rule
  goes in its domain, never in `kit/check` or `kit/validator`.
- Orchestration (calling the store, the hasher and the domain rules in
  order) goes in the handler.
- A service has no shared packages besides `domain` and `contract`.

## Composing the server

`internal/app` is the composition root. HTTP surfaces (probes, API, API
reference, client app) are built independently and mounted on the request
pipeline in `internal/app/handler.go`. Keep each surface free of the others'
dependencies. A surface takes its own parts and the error handler, never the
whole configuration. Process lifecycle changes (signals, draining, shutdown)
go in `internal/app/server`, and shared middleware goes in
`internal/app/pipeline`. Neither may know a surface. See README.md (Backend →
Surfaces and startup).

## Adding a setting

- A setting is an environment variable, read only in `internal/infra/env`
  ([ADR 0018](docs/adr/0018-configuration-from-environment-variables.md)).
  Its name, default, loading and log attr go in its area's file
  (`db.go` for `DB_`), and its row, with its range, in the README's
  Configuration table.
- It loads as one expression in its area's `Vars` literal, which gives the
  collected errors, its name, its default, its parser and its checks:

  ```go
  AuthHashConcurrency: optional(&errs, EnvAuthHashConcurrency, DefaultAuthHashConcurrency,
  	strconv.Atoi, check.AtLeast(1)),
  ```

  `required` takes the same, without a default. The parser is any
  `func(string) (T, error)`: the standard library's, a general one that any
  area may use, such as `parseUint32`, in `parse.go`, or one of the area's
  own values, such as `parsePort`, in the area's file. The checks are
  `func(T) error`: a generic one comes from `kit/check`, even when only
  one setting uses it, and one that can't be made generic, such as
  `postgresURL`, goes in the area's file. When none fits, add a check with
  its unit test, rather than a helper that combines a type with a range. They
  run in order up to the first that fails, on a default too, so a setting
  reports one error, and `Load` reports every problem at once. A check says
  only what is wrong with the value and never quotes a secret; `env` adds the
  variable's name.
- A rule across variables goes in the step at the end of `Load`
  (`checkAcross`), which skips the rules of a variable that failed.
- Reject a value nobody could mean, even if the code would cope with it:
  a negative delay is a typo, and starting with it hides the mistake.
  Accept one that's only unusual, such as a very high limit, or that has
  a documented meaning, such as a 0 that turns something off. When it
  isn't clear which one a value is, ask the maintainer.
- A constructor in `kit/` or a service's `domain/` also checks its input
  and returns an error, as a guard, since any code can call it. It joins a
  `check.Value(name, value, checks...)` per parameter, so it reports every
  invalid one at once. It checks by hand only a rule across values, such as
  a name used twice, and, as an exception to the `kit/check` rule, that a
  function isn't nil, such as a job's handler. The name says only which
  value it is, in plain words, with its unit in parentheses when it needs
  one: "idle timeout" or "memory (KiB)". It gives no action
  ("validate idle timeout") and no package ("pubsub: buffer"), since the
  constructor's caller adds the context. Code in `infra/` or `app/` that
  only `app.Run` calls trusts the loaded value.
- Tests cover each side of each bound in `env`.

## Rules not enforced by tooling

- Every table has `created_at` and `updated_at` (`timestamptz NOT NULL`, no
  default). INSERT sets both explicitly to `now()`. Every UPDATE sets
  `updated_at = now()`. Never use `time.Now()` for row timestamps, and never
  write `created_at` after insert.
- Every create, update and delete of a learning card takes its owner's next
  change number before it touches the card, in the same transaction, and
  publishes the number with its event. One that finds no card is rolled back,
  so it takes no number. Every query on cards leaves out the deleted ones
  (`deleted_at IS NULL`), except those about deletions, `changes` and
  `cleanup`: only its tests check that, so they include a deleted card ([ADR
  0080](docs/adr/0080-card-changes-are-numbered-per-owner.md)).
- Job handlers are idempotent: delivery is at least once, so a job can run
  more than once, or on several instances at once
  ([ADR 0051](docs/adr/0051-background-and-scheduled-jobs.md)). Say why in
  the handler's doc comment.
- In the backend, what a constructor, or a function like it such as
  `rdb.Connect`, is configured with is a `Config`, never an `Options`, with a
  prefix where the package's name doesn't say whose it is
  (`httpkit.RouterConfig`). A parameter or field that holds one is `cfg`. A type
  with a meaning of its own, such as `password.Params` or `ratelimit.Limit`,
  keeps its name.
- Work that waits on the database has a time limit
  ([ADR 0077](docs/adr/0077-one-time-limit-for-work-that-uses-the-database.md)):
  a request, a job's run and an answer to a question have theirs already.
  What starts or registers any other work sets its limit, from
  `APP_OPERATION_TIMEOUT`, rather than the handler. A job that needs longer
  does one batch per run.
- Prefer the standard library. Ask before adding a Go dependency.
- Write SQL by hand, without an ORM or query builder.
- Errors reach clients only through the shared error shape in `README.md`
  (Backend → API, error response format and codes). Add any new error code to
  that table and to the spec.
- Regenerate `internal/infra/apidocs/dist/openapi.json` with
  `make be-api-bundle` rather than editing it by hand.
- Add a new migration when the schema changes. Squashing migrations belonging
  to one feature or editing existing migrations is permitted only after asking
  the user and receiving approval. Agents never do either on their own; they
  add a new migration. See [ADR 0017](docs/adr/0017-migration-policy.md).
- Keep the shared lint rules in `backend/.golangci.yml` intact. Follow
  `README.md` (Linting → Exclusion policy) for one-off exceptions.
- Examples and test data (spec examples, tests, fuzz seeds, docs) use neutral
  values such as `user@example.com`, never the maintainer's or another real
  person's name. Where the reference branch or other existing code has a real
  name, replace it.

## Decisions

Architecture decisions are recorded in `docs/adr/`. Before changing an area,
check the index in `docs/adr/README.md` for a record that covers it. Follow
Accepted and In progress decisions. If one seems wrong, stop and propose an
amending or superseding record instead of changing the code to contradict it.
Before writing a record or changing one, read the Rules in
`docs/adr/README.md`. `docs/adr/archive/` is history only: ignore it and never
follow an archived record.

Edit an In progress record only in a pull request for one of the issues in its
`Work:` line. Never change a record's status, except to set Accepted, in the
record and its index row, in the pull request that completes the last of those
issues.

## Checks handled by tooling

Package boundaries (depguard), env access only in `internal/infra/env`, `slog`
only for logging, formatting, tidy modules, a fresh spec bundle, test file
names matching their build tags, a leak-checking `TestMain` in every test
package, shell scripts passing ShellCheck, and a width of 80 columns for
Markdown, the API spec's text, and the comments in code, CSS, SQL, YAML, shell
and Make files are all checked by `make check`. Resolve findings in the code
while preserving these checks. For the width, rewrap rather than exempt; a
line that can't break, such as a long URL, is exempt.
