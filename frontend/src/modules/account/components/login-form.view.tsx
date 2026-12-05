import { FormError } from "@/shared/components/form-error";
import { Button } from "@/shared/ui/button";
import { Field, FieldError, FieldLabel } from "@/shared/ui/field";

import type { LoginFormState } from "./login-form.state";

// The login form's markup (ADR 0042): a plain vertical stack of the email
// and the password, each with its label above and its error below, then
// the form-level message directly above the full-width button (ADR 0053).
// No placeholders repeat the labels. noValidate: the form's own checks
// report in its own words, not the browser's bubbles.
export function LoginFormView({
  form,
  formRef,
  onSubmit,
  email,
  password,
  formError,
  formErrorRef,
  submitLabel,
  submitDisabled,
}: LoginFormState) {
  return (
    <form ref={formRef} className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
      <Field data-invalid={email.invalid}>
        <FieldLabel htmlFor={email.name}>{email.label}</FieldLabel>
        <form.AppField name="email" validators={email.validators}>
          {(field) => <field.LoginFormEmailField aria-invalid={email.invalid} />}
        </form.AppField>
        {email.invalid && <FieldError errors={email.errors} />}
      </Field>

      <Field data-invalid={password.invalid}>
        <FieldLabel htmlFor={password.name}>{password.label}</FieldLabel>
        <form.AppField name="password" validators={password.validators}>
          {(field) => <field.LoginFormPasswordField aria-invalid={password.invalid} />}
        </form.AppField>
        {password.invalid && <FieldError errors={password.errors} />}
      </Field>

      <FormError message={formError} ref={formErrorRef} />

      <Button type="submit" className="w-full" disabled={submitDisabled}>
        {submitLabel}
      </Button>
    </form>
  );
}
