// How a tab that is behind the changes of a service's resources starts to catch
// up (ADR 0081). The stream's process does it, for as long as it runs
// (src/app/events/catch-up.ts), but a tab can find out anywhere that it's
// behind, as from the answer to a save. So the process leaves here, for its
// query client, what starts it.

import type { QueryClient } from "@tanstack/react-query";

import { invalidateKey } from "../invalidate";
import type { StreamBinding } from "./binding";

// Starts to catch up with the service's changes, unless the tab is doing so
// already. The promise resolves once the tab has caught up, or given up, and
// never rejects.
export type StartCatchUp = (binding: StreamBinding<never>) => Promise<void>;

const providers = new WeakMap<QueryClient, StartCatchUp>();

// Has the query client's tab catch up this way, until the returned function is
// called.
export function provideCatchUp(queryClient: QueryClient, startCatchUp: StartCatchUp): () => void {
  providers.set(queryClient, startCatchUp);
  return () => {
    if (providers.get(queryClient) === startCatchUp) {
      providers.delete(queryClient);
    }
  };
}

// Has the tab, which is behind, catch up, until it has, or gives up. Without
// the stream's process, it does what a tab does that couldn't ask: it loads the
// service's data again.
export async function catchUp(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
): Promise<void> {
  const startCatchUp = providers.get(queryClient);
  if (startCatchUp === undefined) {
    invalidateKey(queryClient, binding.queryKey);
    return;
  }
  await startCatchUp(binding);
}
