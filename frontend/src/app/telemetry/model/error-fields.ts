// What a report says of the error itself: its message and, for an Error,
// its stack. A rejection can carry any value: a string is its own message,
// and anything else is named by its type rather than shown, since it may
// hold anything, input included (ADR 0057).
export function errorFields(error: unknown): { message: string; stack?: string } {
  if (error instanceof Error) {
    return typeof error.stack === "string"
      ? { message: error.message, stack: error.stack }
      : { message: error.message };
  }
  if (typeof error === "string") {
    return { message: error };
  }
  return { message: `non-error value: ${error === null ? "null" : typeof error}` };
}
