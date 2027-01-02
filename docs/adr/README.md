# Architecture Decision Records

Each record captures one decision that is hard to reverse, or that a
reasonable person might make differently: the context, the choice, the
alternatives and the trade-offs. The code shows *what* was decided; these
records explain *why*.

## Rules

- Copy `template.md` to `NNNN-short-title.md`, using the next free number.
  Numbers are never reused or renumbered.
- An Accepted record is not edited, except for its status line and amendment
  notes. To replace a decision, write a new record that supersedes it, and set
  the old record's status to `Superseded by NNNN`.
- To change part of a decision, write a new record that states which rules it
  amends. Once the amendment is in force, keep the original record's status
  and add an `Amended by NNNN` note linking to the amendment and describing its
  scope. Include that link in the index. The remaining rules stay in force.
- "Superseded by" and "Amended by" apply once the new record is in force
  (In progress or Accepted), not only once it's Accepted. The amended record
  keeps its own status.
- Keep each record to about a page. Anything longer is a design doc.
- Add every record in force to the index below; superseded records are
  listed in [`archive/README.md`](archive/README.md).
- New records start as Proposed; agents may propose. Only the maintainer
  moves a record to In progress, Accepted or Rejected. The one exception is
  the status edit that closes an In progress record, which the maintainer
  accepts by merging it.
- A decision built in one pull request becomes Accepted when it's merged. One
  built over several pull requests is moved to In progress, with a `Work:`
  line naming the issues that build it.
- An In progress record is in force: code follows it as if it were Accepted.
  A pull request for one of its listed issues may edit it in place, in a
  commit of its own whose body says what changed and why: the first of the
  pull request's commits before review, or a new commit when a review fix
  needs the record to say something else. An edit that changes
  a rule already built changes that code in the same pull request, so the
  record never describes code that doesn't exist. Any other change waits
  until the maintainer adds its issue to the `Work:` line.
- The pull request that completes the last listed issue sets the record to
  Accepted, in the record and its index row, keeps the `Work:` line, and says
  so in its description. If the work stops before then, the maintainer
  decides the record's status: Accepted for what was built, with the rest
  edited out, or Rejected, with what was built removed.
- Record decisions, not details. Contract details (limits, formats, status
  codes) belong in the OpenAPI spec and the README; change them there.
- When a topic needs three or more records to understand, consolidate: write
  one record stating the current decision in full, list what it consolidates,
  mark the old ones `Superseded by NNNN`, and move them to `archive/`.
  Numbers are never reused.

## Statuses

| Status | Meaning |
| --- | --- |
| Proposed | Written down but not yet in force. Code doesn't rely on it and nobody has to follow it yet. |
| In progress | In force while the issues in its `Work:` line are built. Code follows it, and the pull requests for those issues edit it in place. It becomes Accepted when the last one is done. |
| Accepted | In force. Code follows it; changes require an amending or superseding record. |
| Rejected | Considered and turned down. Kept so the idea isn't proposed again without new arguments. |
| Accepted, Amended by NNNN | A note on an Accepted record linking to a partial change. The record remains Accepted; unaffected rules stay in force. |
| Superseded by NNNN | Replaced by a newer record. Kept as history in `archive/`. |
| Deprecated | No longer applies, and nothing replaced it (for example, the feature it governed was removed). |

## Index

Records in force. Superseded records are kept as history in
[`archive/`](archive/README.md).

| No. | Decision | Status | Tags |
| --- | --- | --- | --- |
| [0001](0001-single-binary-services-as-packages.md) | Single binary now, services as packages | Accepted, Amended by [0066](0066-modules-talk-through-contracts-and-a-dispatcher.md) | back-end, architecture |
| [0002](0002-standard-library-first-minimal-dependencies.md) | Standard library first, minimal dependencies | Accepted | back-end, dependencies |
| [0003](0003-self-contained-server-binary.md) | Self-contained server binary | Accepted | back-end, front-end, architecture |
| [0004](0004-spec-first-open-api-contract.md) | Spec-first OpenAPI contract | Accepted | back-end, api |
| [0005](0005-vertical-slice-per-endpoint.md) | Vertical slice per endpoint | Accepted | back-end, architecture |
| [0006](0006-central-error-handling.md) | Handlers return errors to a central error handler | Accepted, Amended by [0050](0050-client-disconnects-are-not-errors.md) | back-end, api |
| [0008](0008-canonicalize-text-input-before-validating.md) | Canonicalize text input before validating | Accepted | back-end, api |
| [0009](0009-strict-json-request-binding.md) | Strict JSON request binding | Accepted | back-end, api |
| [0011](0011-canonical-ids-and-keyset-pagination.md) | Canonical IDs and keyset pagination | Accepted, Amended by [0022](0022-opaque-pagination-cursor-contract.md) | back-end, api |
| [0013](0013-postgresql-with-handwritten-sql.md) | PostgreSQL with hand-written SQL | Accepted | back-end, database |
| [0014](0014-sql-in-embedded-query-files.md) | SQL in embedded query files | Accepted | back-end, database |
| [0015](0015-uuidv7-ids-generated-by-the-database.md) | UUIDv7 IDs generated by the database | Accepted | back-end, database, api |
| [0016](0016-row-metadata-set-in-store-sql.md) | Row metadata set in store SQL | Accepted, Amended by [0039](0039-last-write-wins-for-user-edited-resources.md), [0040](0040-row-timestamps-in-the-api.md) | back-end, database |
| [0017](0017-migration-policy.md) | Migration policy | Accepted | back-end, database |
| [0018](0018-configuration-from-environment-variables.md) | Configuration from environment variables | Accepted | back-end, configuration |
| [0019](0019-structured-logging-with-slog.md) | Structured logging with slog | Accepted | back-end, observability |
| [0020](0020-pinned-tooling-and-single-quality-gate.md) | Pinned tooling and a single quality gate | Accepted, Amended by [0071](0071-only-the-checks-a-change-needs.md) | back-end, tooling |
| [0022](0022-opaque-pagination-cursor-contract.md) | Opaque pagination cursor contract | Accepted | back-end, api |
| [0025](0025-error-responses.md) | Error responses | Accepted | back-end, front-end, api |
| [0026](0026-request-ids-and-request-logging.md) | Request IDs and request logging | Accepted, Amended by [0050](0050-client-disconnects-are-not-errors.md) | back-end, api, observability |
| [0027](0027-liveness-and-readiness-probes.md) | Liveness and readiness probes | Accepted | back-end, operations, observability |
| [0028](0028-ci-reuses-the-devcontainer-test-database.md) | CI reuses the devcontainer test database and tool versions | Accepted, Amended by [0071](0071-only-the-checks-a-change-needs.md) | back-end, tooling |
| [0029](0029-http-surfaces-composed-in-one-place.md) | HTTP surfaces composed in one place | Accepted, Amended by [0079](0079-api-middleware-time-limit-and-session-use.md) | back-end, architecture |
| [0030](0030-server-state-owned-by-tanstack-query.md) | Server state owned by TanStack Query, organized by backend service | Accepted, Amended by [0031](0031-generated-api-types-and-typed-fetch-client.md), [0036](0036-pages-read-route-data-components-take-props.md), [0039](0039-last-write-wins-for-user-edited-resources.md), [0065](0065-card-changes-pushed-over-server-sent-events.md), [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md), [0075](0075-one-client-owns-the-tabs-session.md) | front-end, architecture, api |
| [0031](0031-generated-api-types-and-typed-fetch-client.md) | Generated API types and a typed fetch client | Accepted, Amended by [0075](0075-one-client-owns-the-tabs-session.md) | front-end, api, tooling |
| [0032](0032-stateful-fake-backend-with-msw.md) | Stateful fake backend with MSW | Accepted, Amended by [0039](0039-last-write-wins-for-user-edited-resources.md) | front-end, testing, api |
| [0033](0033-oxlint-and-oxfmt-for-the-client-app.md) | Oxlint and oxfmt for the client app | Accepted, Amended by [0037](0037-client-lint-config-written-in-typescript.md) | front-end, tooling |
| [0034](0034-browser-tests-with-playwright.md) | Browser tests with Playwright | Accepted, Amended by [0071](0071-only-the-checks-a-change-needs.md), [0074](0074-ci-uses-the-runner-images-libraries-for-chromium.md) | front-end, testing, tooling |
| [0035](0035-client-app-modules-by-user-activity.md) | Client app modules by user activity | Accepted, Amended by [0036](0036-pages-read-route-data-components-take-props.md), [0042](0042-component-structure-logic-state-and-view.md), [0061](0061-generic-client-code-in-kit-and-layered-imports.md) | front-end, architecture |
| [0036](0036-pages-read-route-data-components-take-props.md) | Pages read route data, components take props, widgets own theirs | Accepted, Amended by [0042](0042-component-structure-logic-state-and-view.md) | front-end, architecture |
| [0037](0037-client-lint-config-written-in-typescript.md) | Client lint config written in TypeScript | Accepted | front-end, tooling |
| [0038](0038-form-validation-errors.md) | Form validation errors | Accepted, Amended by [0041](0041-feedback-toasts-page-states-and-navigation-progress.md), [0053](0053-form-level-errors-for-rules-about-the-whole-form.md) | front-end, forms, api |
| [0039](0039-last-write-wins-for-user-edited-resources.md) | Last write wins for user-edited resources | Accepted, Amended by [0080](0080-card-changes-are-numbered-per-owner.md) | back-end, front-end, api, database |
| [0040](0040-row-timestamps-in-the-api.md) | Row timestamps in the API | Accepted | back-end, front-end, api |
| [0041](0041-feedback-toasts-page-states-and-navigation-progress.md) | Feedback: toasts, page states and navigation progress | Accepted, Amended by [0053](0053-form-level-errors-for-rules-about-the-whole-form.md), [0076](0076-a-success-toast-for-someone-who-left.md) | front-end, ux, accessibility |
| [0042](0042-component-structure-logic-state-and-view.md) | Component structure: logic, state and view | Accepted, Amended by [0044](0044-named-values-in-components.md) | front-end, architecture, testing |
| [0043](0043-unit-and-component-tests-with-vitest.md) | Unit and component tests with Vitest | Accepted | front-end, testing |
| [0044](0044-named-values-in-components.md) | Named values in components | Accepted | front-end, architecture |
| [0045](0045-ui-text-inline-in-sentence-case.md) | UI text inline, in sentence case | Accepted | front-end, ux |
| [0046](0046-accounts-and-passwords.md) | Accounts and passwords | Accepted, Amended by [0049](0049-email-addresses-checked-against-rfc-5322-syntax.md), [0068](0068-registration-creates-an-account-and-no-session.md) | back-end, security, api |
| [0047](0047-cookie-sessions-and-cross-site-request-protection.md) | Cookie sessions and cross-site request protection | Accepted, Amended by [0057](0057-client-app-error-reports.md), [0068](0068-registration-creates-an-account-and-no-session.md), [0079](0079-api-middleware-time-limit-and-session-use.md) | back-end, security, api |
| [0048](0048-request-limits-for-login-and-registration.md) | Request limits for login and registration | Accepted, Amended by [0052](0052-rate-limits-key-ipv6-clients-by-64-network.md) | back-end, security, api |
| [0049](0049-email-addresses-checked-against-rfc-5322-syntax.md) | Email addresses checked against RFC 5322 syntax | Accepted | back-end, api |
| [0050](0050-client-disconnects-are-not-errors.md) | Client disconnects are not errors | Accepted | back-end, observability |
| [0051](0051-background-and-scheduled-jobs.md) | Background and scheduled jobs | Accepted | back-end, architecture, database |
| [0052](0052-rate-limits-key-ipv6-clients-by-64-network.md) | Rate limits key IPv6 clients by their /64 network | Accepted | back-end, security, api |
| [0053](0053-form-level-errors-for-rules-about-the-whole-form.md) | Form-level errors for rules about the whole form | Accepted | front-end, forms, ux, accessibility |
| [0054](0054-client-app-authentication.md) | Client app authentication | Accepted, Amended by [0065](0065-card-changes-pushed-over-server-sent-events.md), [0068](0068-registration-creates-an-account-and-no-session.md), [0075](0075-one-client-owns-the-tabs-session.md) | front-end, security, ux |
| [0055](0055-resources-belong-to-the-user-who-created-them.md) | Resources belong to the user who created them | Accepted | back-end, database, security, api |
| [0056](0056-the-user-and-session-in-request-logs.md) | The user and session in request logs | Accepted | back-end, observability, security |
| [0057](0057-client-app-error-reports.md) | Client app error reports | Accepted, Amended by [0062](0062-errors-the-client-app-throws-carry-no-user-input.md), [0063](0063-error-reports-wait-out-a-rate-limit.md), [0064](0064-query-and-mutation-failures-that-arent-api-errors-are-reported.md), [0075](0075-one-client-owns-the-tabs-session.md), [0079](0079-api-middleware-time-limit-and-session-use.md), [0082](0082-the-error-trail-records-the-event-stream-and-each-session-change.md) | front-end, back-end, observability, security |
| [0058](0058-field-errors-collected-up-to-a-limit.md) | Field errors collected up to a limit | Accepted, Amended by [0059](0059-validation-rules-run-lazily-field-rules-in-domain.md) | back-end, api, security |
| [0059](0059-validation-rules-run-lazily-field-rules-in-domain.md) | Validation rules run lazily, field rules in domain | Accepted | back-end, api |
| [0061](0061-generic-client-code-in-kit-and-layered-imports.md) | Generic client code in kit, and layered imports | Accepted, Amended by [0075](0075-one-client-owns-the-tabs-session.md) | front-end, architecture |
| [0062](0062-errors-the-client-app-throws-carry-no-user-input.md) | Errors the client app throws carry no user input | Accepted | front-end, observability, security |
| [0063](0063-error-reports-wait-out-a-rate-limit.md) | Error reports wait out a rate limit | Accepted | front-end, observability |
| [0064](0064-query-and-mutation-failures-that-arent-api-errors-are-reported.md) | Query and mutation failures that aren't API errors are reported | Accepted | front-end, back-end, observability |
| [0065](0065-card-changes-pushed-over-server-sent-events.md) | Card changes pushed over server-sent events | Accepted, Amended by [0068](0068-registration-creates-an-account-and-no-session.md), [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md), [0079](0079-api-middleware-time-limit-and-session-use.md), [0080](0080-card-changes-are-numbered-per-owner.md), [0081](0081-a-tab-applies-card-changes-in-order.md), [0082](0082-the-error-trail-records-the-event-stream-and-each-session-change.md) | back-end, front-end, api, architecture |
| [0066](0066-modules-talk-through-contracts-and-a-dispatcher.md) | Modules talk through contracts and a dispatcher | Accepted, Amended by [0077](0077-one-time-limit-for-work-that-uses-the-database.md) | back-end, architecture |
| [0068](0068-registration-creates-an-account-and-no-session.md) | Registration creates an account and no session | Accepted, Amended by [0075](0075-one-client-owns-the-tabs-session.md), [0079](0079-api-middleware-time-limit-and-session-use.md) | back-end, front-end, security, api |
| [0071](0071-only-the-checks-a-change-needs.md) | Only the checks a change needs | Accepted | back-end, front-end, testing, tooling |
| [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md) | Changes are written into the cache, and a fetch under way finishes | Accepted, Amended by [0075](0075-one-client-owns-the-tabs-session.md), [0081](0081-a-tab-applies-card-changes-in-order.md) | front-end, back-end, api, architecture |
| [0074](0074-ci-uses-the-runner-images-libraries-for-chromium.md) | CI uses the runner image's libraries for Chromium | Accepted | front-end, testing, tooling |
| [0075](0075-one-client-owns-the-tabs-session.md) | One client owns the tab's session | Accepted | front-end, architecture, security, ux |
| [0076](0076-a-success-toast-for-someone-who-left.md) | A success toast for someone who left | Accepted | front-end, ux, accessibility |
| [0077](0077-one-time-limit-for-work-that-uses-the-database.md) | One time limit for work that uses the database | Accepted, Amended by [0079](0079-api-middleware-time-limit-and-session-use.md) | back-end, database, configuration, operations |
| [0079](0079-api-middleware-time-limit-and-session-use.md) | API middleware, the request's time limit and session use | Accepted | back-end, architecture, security, api |
| [0080](0080-card-changes-are-numbered-per-owner.md) | Card changes are numbered per owner | Accepted | back-end, api, database, architecture |
| [0081](0081-a-tab-applies-card-changes-in-order.md) | A tab applies card changes in order | Accepted | front-end, architecture |
| [0082](0082-the-error-trail-records-the-event-stream-and-each-session-change.md) | The error trail records the event stream and each session change | Accepted | front-end, back-end, observability |
