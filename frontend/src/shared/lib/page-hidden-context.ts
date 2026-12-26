import { createContext, useContext } from "react";

// Whether the page is hidden while it stays mounted, as the layout of the
// pages behind the login hides the last user's page while it loads for
// another user (ADR 0069). For the components in src/shared/ui/ that render
// outside the page, such as a dialog, which hiding the page doesn't hide:
// each reads it and closes. Without a provider, the page shows.
export const PageHiddenContext = createContext(false);

export function useIsPageHidden(): boolean {
  return useContext(PageHiddenContext);
}
