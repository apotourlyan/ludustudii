# 0071. Only the checks a change needs

- Status: Accepted
- Date: 2026-12-27
- Tags: back-end, front-end, testing, tooling
- Amends: [0020](0020-pinned-tooling-and-single-quality-gate.md) (`make
  check` no longer defines "done" for every commit and pull request: each
  runs the checks its files need, and `main` runs everything),
  [0028](0028-ci-reuses-the-devcontainer-test-database.md) (CI's gate for code
  is the Make targets a change needs, run as parallel jobs, and a job named
  `make check` that requires them to pass, not the `make check` target) and
  [0034](0034-browser-tests-with-playwright.md) (a pull request that can't
  affect the end-to-end tests skips them, `make check-branch` runs them
  before a push, and the browser tests also run daily)

## Context

0020 has one command define "done", and everyone run it. The repository has
since grown a client app with two browser suites, so a change to one half
waits for the tests of the other, once per commit locally and again on every
push in CI. The only way out is a commit's type: a `docs` commit skips the
suites, on its author's word.

The halves meet in few places. The API spec's bundle is the contract between
them: the client app's types are generated from it, and one of its unit
tests reads it. Some dependency files are also read across: the backend
embeds the API reference's script from the client app's packages, and
ShellCheck, which lints the repository's scripts, is pinned with the
backend's tools. Only the end-to-end tests run both halves together.

The ruleset on `main` requires the checks named `make check` and
`make test-e2e`. It doesn't require a branch to be up to date with `main`.

## Decision

- **One script maps changed files to checks,** for local runs and CI alike.
  The files are those that differ from a base, deleted ones and both names
  of a renamed one included. Each file takes the first row that matches it,
  and the change runs the checks of all its files:

  | Changed file | Checks |
  | --- | --- |
  | Markdown, anywhere | The text checks |
  | The API spec and its bundle, a dependency file the other half or the repository's checks read, a shell script, `scripts/`, the make files, `.github/`, `.devcontainer/` | Everything |
  | The rest of `frontend/` | The text checks, the client app's static checks, unit and integration tests, and the end-to-end tests |
  | The rest of `backend/` | The text checks, the backend's static checks, unit and integration tests, and the end-to-end tests |
  | Any other path | Everything |

- **When in doubt, everything runs.** A path the script doesn't know runs
  everything, and a base it can't read is an error, never an empty list.
- **The static checks are split the same way**, into the text checks, each
  half's, and the repository's own. `make check-static` runs all of them.
- **`make check` still runs everything it did**: every static check, and both
  halves' unit and integration tests.
- **`make check-commit` runs the static checks and unit tests the last
  commit's files need**, whatever its type. The type no longer decides what
  runs.
- **`make check-branch` runs every suite the branch affects** against a given
  base, the end-to-end tests included. It runs once before each push.
- **On a pull request, CI runs the parts as parallel jobs** and skips those
  the change doesn't affect. Each part is a Make target (0028).
- **The required checks keep their names.** `make check` becomes a job that
  always runs. It passes only when the mapping succeeded and every part
  either passed, or was skipped because the mapping left it out. A part that
  failed, was cancelled, or was skipped for any other reason fails it.
- **No workflow has a path filter.** A workflow a filter skips never reports
  its required checks, and the pull request waits for them forever. A job
  skipped by its own condition reports success.
- **Every push to `main` runs everything**, the end-to-end tests included.
- **A daily run on `main` repeats the browser tests**, integration and
  end-to-end, several times each, to find the flaky ones. It isn't a
  required check.

## Alternatives considered

- **Everything on every change, in parallel jobs.** Faster in CI and nothing
  to map, but local runs, where most of the waiting is, stay as they are.
- **Path filters in the workflows.** No script, but they leave required
  checks pending, and local runs would need a second copy of the mapping.
- **A third-party action that lists changed files.** The same second copy,
  and a dependency with access to the workflow.
- **A build system that tracks each check's inputs** (Bazel, Nx, Turborepo).
  Finer and safer than folders, but a large tool to adopt for two halves
  that meet in a few files.
- **Trusting the commit's type further**, such as a type per half. It's the
  author's claim; the files are a fact.
- **`make check-commit` with every affected suite.** Each commit would be
  fully tested, at the cost of browser and database tests for every commit
  of every rebase.

## Consequences

- A change to one half no longer waits for the other's tests, and a change
  to the text waits for no suite.
- **A commit inside a pull request can fail an integration or end-to-end
  test unnoticed until the push.** This is accepted: pull requests are
  squash-merged, so only the result, which every affected suite has tested,
  reaches `main`.
- **A wrong mapping skips a check that would have failed.** The run on `main`
  finds it, but after the merge. A new read across the halves has to be added
  to the mapping; its test table covers the known ones, and review the rest.
- Two pull requests that pass apart can fail together, as before. The run on
  `main` tests the combination.
- Parallel jobs each set up their tools, so a change to both halves uses more
  runner time than one job did, though it finishes sooner.
- A test that already fails now and then will fail the daily run until it's
  fixed. That is its purpose.
- Enforced by the script's own test, which `make check` runs, and by the
  `make check` job. That the push was preceded by `make check-branch` is
  enforced only by this record and CI.
