# 0074. CI uses the runner image's libraries for Chromium

- Status: Accepted
- Date: 2026-12-29
- Tags: front-end, testing, tooling
- Amends: [0034](0034-browser-tests-with-playwright.md) (CI no longer
  installs the system libraries Chromium needs; the devcontainer still does)

## Context

[0034](0034-browser-tests-with-playwright.md) has Playwright install
Chromium together with the system libraries it needs, in the devcontainer
and in CI alike. The devcontainer needs that: its `golang` image lacks some
of them.

GitHub's Ubuntu runner image already has every library Chromium needs. On
it, the install only added nine font packages and upgraded three Pango
libraries. It took about 10 to 14 seconds of each browser job, on every
run, since system packages aren't cached. It also made each of those jobs
depend on Ubuntu's mirrors, so the step had to retry for a mirror that was
slow or down.

## Decision

This record amends one rule of 0034, that CI installs Chromium's system
libraries as the devcontainer does. The rest of 0034 stays in force.

- **CI installs only the browser**, through Playwright and cached by
  version, as before. Its system libraries are the runner image's.
- **The devcontainer still installs the libraries** with Playwright, on
  every rebuild.

## Alternatives considered

- **Keeping the step, with its retries.** CI and the devcontainer would
  install the same packages, but every browser job would pay for libraries
  it already has, and could fail because of a mirror.
- **Caching the packages.** No mirror on most runs, but a cache to key and
  maintain, for packages the tests pass without.
- **Running the browser jobs in Playwright's Docker image.** It has the
  libraries and the fonts, but its tag would be a second pin of the
  Playwright version, which 0034 avoids.

## Consequences

- Each browser job is shorter, and none depends on Ubuntu's mirrors.
- CI relies on what `ubuntu-latest` contains. If a later image drops a
  library, Chromium doesn't start and every browser test fails, until the
  install step is back.
- CI no longer has the fonts the step added, which the devcontainer has.
  Text they cover, such as the Japanese in the tests' cards, can look
  different in a failed test's screenshot from CI, or take up a different
  space. No test compares images, and those that measure the page's layout
  pass without the fonts.
- Nothing checks the libraries on their own: the browser tests are what
  shows that they are there.
