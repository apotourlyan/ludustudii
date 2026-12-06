import { Button } from "@/shared/ui/button";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/shared/ui/field";

import type { RegisterFormState } from "./register-form.state";

// The register form's markup (ADR 0042): a plain vertical stack of the
// email and the password, each with its label above and its error below,
// the password's hint between the input and its error, then the
// full-width button. The hint is always shown, and describes the input.
// No placeholders repeat the labels. noValidate: the form's own checks
// report in its own words, not the browser's bubbles.
export function RegisterFormView({
  form,
  formRef,
  onSubmit,
  email,
  password,
  submitLabel,
  submitDisabled,
}: RegisterFormState) {
  const passwordHintId = `${password.name}-hint`;

  return (
    <form ref={formRef} className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
      <Field data-invalid={email.invalid}>
        <FieldLabel htmlFor={email.name}>{email.label}</FieldLabel>
        <form.AppField name="email" validators={email.validators}>
          {(field) => <field.RegisterFormEmailField aria-invalid={email.invalid} />}
        </form.AppField>
        {email.invalid && <FieldError errors={email.errors} />}
      </Field>

      <Field data-invalid={password.invalid}>
        <FieldLabel htmlFor={password.name}>{password.label}</FieldLabel>
        <form.AppField name="password" validators={password.validators}>
          {(field) => (
            <field.RegisterFormPasswordField
              aria-invalid={password.invalid}
              aria-describedby={passwordHintId}
            />
          )}
        </form.AppField>
        <FieldDescription id={passwordHintId}>{password.hint}</FieldDescription>
        {password.invalid && <FieldError errors={password.errors} />}
      </Field>

      <Button type="submit" className="w-full" disabled={submitDisabled}>
        {submitLabel}
      </Button>
    </form>
  );
}
