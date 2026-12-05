import { WarningIcon } from "@phosphor-icons/react/dist/csr/Warning";
import type { Ref } from "react";

import { Alert, AlertTitle } from "@/shared/ui/alert";

interface FormErrorProps {
  // The form-level message, or undefined for none.
  message: string | undefined;
  // useFormFailure's formErrorRef, which it focuses when no field shows an
  // error.
  ref?: Ref<HTMLDivElement>;
}

// A form-level error (ADR 0053): a failure about the form's values
// together, such as a failed login, in the form, directly above its
// buttons. An alert, so assistive technology announces it when it
// appears, and focusable from script only, so useFormFailure can move the
// focus to it. Renders nothing without a message.
export function FormError({ message, ref }: FormErrorProps) {
  if (message === undefined) {
    return null;
  }
  return (
    <Alert ref={ref} variant="destructive" role="alert" tabIndex={-1}>
      <WarningIcon aria-hidden="true" />
      <AlertTitle>{message}</AlertTitle>
    </Alert>
  );
}
