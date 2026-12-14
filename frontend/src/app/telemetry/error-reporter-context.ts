import { createContext, useContext } from "react";

import type { ErrorReporter } from "./reporter";

// The app's error reporter (ADR 0057), for this folder's hooks, through
// which the rest of the app reports what it sees: App provides the one
// main.tsx starts. Lint lets no other file import it, but app.tsx and
// tests. Without a provider, as in most tests, there is none, and nothing
// is reported.
export const ErrorReporterContext = createContext<ErrorReporter | undefined>(undefined);

export function useErrorReporter(): ErrorReporter | undefined {
  return useContext(ErrorReporterContext);
}
