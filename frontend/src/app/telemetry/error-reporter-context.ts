import { createContext, useContext } from "react";

import type { ErrorReporter } from "./reporter";

// The app's error reporter (ADR 0057), for the hooks and components that
// report what they see: App provides the one main.tsx starts. Without a
// provider, as in most tests, there is none, and nothing is reported.
export const ErrorReporterContext = createContext<ErrorReporter | undefined>(undefined);

export function useErrorReporter(): ErrorReporter | undefined {
  return useContext(ErrorReporterContext);
}
