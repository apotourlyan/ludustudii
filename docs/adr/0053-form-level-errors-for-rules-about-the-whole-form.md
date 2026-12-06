# 0053. Form-level errors for rules about the whole form

- Status: Accepted
- Date: 2026-12-05
- Tags: front-end, forms, ux, accessibility
- Amends: [0038](0038-form-validation-errors.md),
  [0041](0041-feedback-toasts-page-states-and-navigation-progress.md)

## Context

[0038](0038-form-validation-errors.md) puts a server's verdict on a field on
that field, and sends everything not about a field to a notification, which
[0041](0041-feedback-toasts-page-states-and-navigation-progress.md) made a
toast.

Some business rules judge a form's values together and belong to no single
field. A failed login is the first: the email and the password are wrong
as a pair, and naming either one would mislead, and would tell an attacker
which emails have accounts. As a toast, the verdict sits in a corner, away
from the values it judges, and stays after they're corrected. Login pages
generally show it in the form.

## Decision

- **A rule about the whole form is a form-level error.** It is shown in
  the form, directly above its buttons, and is about the values sent, as a
  field error is about its field.
- **A form names the failures that are its own**, by error code, with its
  wording and the field to focus, as it names the field codes it can place
  (0038). The first is login's `invalid_credentials`. A code the form
  doesn't name is not a form-level error.
- **It clears when any field changes**, and on the next submit. The server
  judged the values that were sent, and changed values haven't been judged
  (as 0038 decides for field errors).
- **It is announced, and it never takes the focus.** The focus moves to the
  first invalid field when a field shows an error (0038), and otherwise to
  the field the form names for that failure, such as the password for a
  failed login, with its text selected so the next attempt replaces it.
- **Everything else is unchanged.** Field errors stay on their fields
  (0038). Failures that aren't verdicts on the values are toasts (0041):
  network failures, 5xx, 404, 429, `bind_error`, and field errors the form
  can't place. Contract mismatches are still logged.

This amends 0038's rule that everything not about a field is a
notification, and 0041's rule that a toast reports a failure not about a
field: a rule about the whole form is shown in the form.

## Alternatives considered

- **A toast, as 0041 decides for everything not about a field.** This
  keeps one channel, but the verdict is away from the values it judges,
  and it outlives their correction until dismissed.
- **Attach it to one of the fields.** This fits 0038 unchanged, but the
  message then blames a field that may be right, and for login it hints
  which emails exist.
- **Every non-field failure in the form.** This keeps a failed save next to
  its button. But network failures, server errors and contract mismatches
  aren't about the values, and 0041 already reports them consistently
  across forms and other actions.

## Consequences

- Each form that has such a rule gets one place for its message, rendered
  by a shared component. The shared failure helper splits a failed submit
  into field errors, the form-level error and the rest.
- Forms without such a rule, such as the card form today, are unaffected.
- How the API expresses a rule that spans several fields inside a
  validation error, rather than as its own code like `invalid_credentials`,
  is decided when the first such rule appears.
