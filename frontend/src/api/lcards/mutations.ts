import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { ApiError } from "../http";
import { invalidateKey } from "../invalidate";
import { lcardKeys } from "./queries";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A mutation's success invalidates the queries the change affects, which
// refetch them, whether or not the event stream is connected, until the
// mutations write the server's answer into the cache (#185). The change's
// event reaches every tab too, this one included (events.ts, ADR 0065):
// the event and the refetch are both idempotent, so whichever comes second
// changes nothing. A 404 from a write invalidates too: the card was deleted
// elsewhere.
//
// The mutations don't wait for their invalidations: a mutation settles as soon
// as the server answers, and the UI navigates or resets at once while the
// invalidated queries refetch in the background (ADR 0030). A failed
// refetch keeps the old data. After a success, the refetch replaces a fetch
// under way, whose answer may be from before the change. After a 404, that
// fetch finishes first, since a page's load may be waiting for it
// (invalidateKey, ADR 0072).

export function useCreateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createLearningCard,
    onSuccess: () => {
      invalidateKey(queryClient, lcardKeys.lists(), { cancelFetches: true });
    },
  });
}

export function useUpdateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: updateLearningCard,
    onSuccess: (_data, { id }) => invalidateCard(queryClient, id, { cancelFetches: true }),
    onError: (error, { id }) => invalidateIfNotFound(queryClient, error, id),
  });
}

export function useDeleteLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationKey: lcardKeys.deletion(),
    mutationFn: deleteLearningCard,
    onSuccess: (_data, { id }) => {
      // Drop the deleted card's cache entry so it is not refetched into a 404.
      queryClient.removeQueries({ queryKey: lcardKeys.detail(id), exact: true });
      invalidateKey(queryClient, lcardKeys.lists(), { cancelFetches: true });
    },
    onError: (error, { id }) => invalidateIfNotFound(queryClient, error, id),
  });
}

// Marks the card's list and detail queries stale, refetching those on screen.
function invalidateCard(
  queryClient: QueryClient,
  id: string,
  options?: { cancelFetches: boolean },
): void {
  invalidateKey(queryClient, lcardKeys.lists(), options);
  invalidateKey(queryClient, lcardKeys.detail(id), options);
}

// A 404 from a write means the card was deleted elsewhere. The mutation
// still fails, so its error is shown (a toast, ADR 0041), and
// the card's queries refetch, so the list stops showing it and the card's
// pages show it as gone.
function invalidateIfNotFound(queryClient: QueryClient, error: Error, id: string): void {
  if (error instanceof ApiError && error.failure.kind === "http" && error.failure.status === 404) {
    invalidateCard(queryClient, id);
  }
}
