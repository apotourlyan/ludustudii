import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { isStreamConnected } from "../events";
import { ApiError } from "../http";
import { lcardKeys } from "./queries";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// While the event stream is connected, a mutation's success leaves the
// cache to the stream: the change's event reaches every tab, this one
// included, and writes it into the cache (card-events.ts, ADR 0065). While
// it isn't, the mutation invalidates the queries the change affects, which
// refetch them. A 404 from a write invalidates either way: the card was
// deleted elsewhere, maybe while the stream wasn't connected.
//
// The mutations don't wait for their invalidations: a mutation settles as soon
// as the server answers, and the UI navigates or resets at once while the
// invalidated queries refetch in the background (ADR 0030). The promises
// never reject; a failed refetch keeps the old data.

export function useCreateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createLearningCard,
    onSuccess: () => {
      if (!isStreamConnected()) {
        void queryClient.invalidateQueries({ queryKey: lcardKeys.lists() });
      }
    },
  });
}

export function useUpdateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: updateLearningCard,
    onSuccess: (_data, { id }) => {
      if (!isStreamConnected()) {
        invalidateCard(queryClient, id);
      }
    },
    onError: (error, { id }) => invalidateIfNotFound(queryClient, error, id),
  });
}

export function useDeleteLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationKey: lcardKeys.deletion(),
    mutationFn: deleteLearningCard,
    onSuccess: (_data, { id }) => {
      // Drop the deleted card's cache entry so it is not refetched into a 404,
      // whether or not the stream is connected: the card's page is leaving.
      queryClient.removeQueries({ queryKey: lcardKeys.detail(id), exact: true });
      if (!isStreamConnected()) {
        void queryClient.invalidateQueries({ queryKey: lcardKeys.lists() });
      }
    },
    onError: (error, { id }) => invalidateIfNotFound(queryClient, error, id),
  });
}

// Marks the card's list and detail queries stale, refetching those on screen.
function invalidateCard(queryClient: QueryClient, id: string): void {
  void queryClient.invalidateQueries({ queryKey: lcardKeys.lists() });
  void queryClient.invalidateQueries({ queryKey: lcardKeys.detail(id) });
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
