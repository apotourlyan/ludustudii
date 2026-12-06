import { WarningIcon } from "@phosphor-icons/react/dist/csr/Warning";

import { Alert, AlertTitle } from "@/shared/ui/alert";

interface FormErrorProps {
  // The form-level message, or undefined for none.
  message: string | undefined;
}

// A form-level error (ADR 0053): a failure about the form's values
// together, such as a failed login, in the form, directly above its
// buttons. An alert, so assistive technology announces it when it
// appears, wherever the focus is; it never takes the focus, which goes to
// the field the user edits next (useFormFailure). Renders nothing without
// a message.
export function FormError({ message }: FormErrorProps) {
  if (message === undefined) {
    return null;
  }
  return (
    <Alert variant="destructive" role="alert">
      <WarningIcon aria-hidden="true" />
      <AlertTitle>{message}</AlertTitle>
    </Alert>
  );
}
