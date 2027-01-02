// How far this tab has come with the changes of a service's resources, which
// the server numbers per user, without gaps (ADR 0081).

import { hashKey, type QueryClient, type QueryKey } from "@tanstack/react-query";

import type { StreamBinding } from "./binding";

export interface ChangeProgress {
  // The tab's number: its data has every change up to this one. Undefined
  // until the tab's first answer gives it one.
  appliedChange: number | undefined;
  // The highest number of a change that the tab has heard of, 0 before any.
  latestKnownChange: number;
}

const NO_PROGRESS: ChangeProgress = { appliedChange: undefined, latestKnownChange: 0 };

// The tab's progress with the service's changes.
export function getProgress(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
): ChangeProgress {
  return queryClient.getQueryData<ChangeProgress>(progressKey(binding)) ?? NO_PROGRESS;
}

// Changes the tab's progress with the service's changes. It's an entry of the
// query cache, so it goes when the cache is cleared for a change of user
// (clearUserData), as the data it's about does. Nothing watches the entry, so
// it's made to be kept until then.
export function setProgress(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  change: Partial<ChangeProgress>,
): void {
  const options = queryClient.defaultQueryOptions({
    queryKey: progressKey(binding),
    gcTime: Infinity,
  });
  queryClient
    .getQueryCache()
    .build(queryClient, options)
    .setData({ ...getProgress(queryClient, binding), ...change });
}

// Whether the tab has heard of a change that its data lacks. Without a number
// it isn't behind: it has no data yet.
export function isBehind(queryClient: QueryClient, binding: StreamBinding<never>): boolean {
  const { appliedChange, latestKnownChange } = getProgress(queryClient, binding);
  return appliedChange !== undefined && appliedChange < latestKnownChange;
}

// Calls the listener each time the tab's progress with the service's changes
// moves, or goes with the cache, until the returned function is called.
export function watchProgress(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  listener: () => void,
): () => void {
  const queryHash = hashKey(progressKey(binding));
  return queryClient.getQueryCache().subscribe((event) => {
    if (event.query.queryHash === queryHash) {
      listener();
    }
  });
}

// The entry's key, outside the service's own, whose queries are invalidated,
// and written into, together.
function progressKey({ queryKey }: StreamBinding<never>): QueryKey {
  return ["change-progress", ...queryKey];
}
