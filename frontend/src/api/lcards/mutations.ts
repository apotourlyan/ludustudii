import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { writeEvent } from "../events";
import { ApiError } from "../http";
import { rememberCurrentUser } from "../identity";
import { invalidateKey } from "../invalidate";
import { lcardsStream, setDetail, type CardEvent } from "./events";
import { lcardKeys } from "./queries";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A create and an update write the card the server answers with into the
// cache, whether or not the event stream is connected, and no request
// follows: into the lists, as its event does (events.ts), and into its
// detail, so the card's page opens at once. The event reaches this tab too,
// before the answer or after it, and whichever comes second changes
// nothing. The answer is written only while the user who sent the request
// is logged in: a logout clears the cache, and the request goes on (ADR
// 0072).
//
// A delete's success invalidates the lists, which refetch, until it takes
// the card out itself (#185). A 404 from a write invalidates the card's
// queries: the card was deleted elsewhere.
//
// The mutations don't wait for their invalidations: a mutation settles as soon
// as the server answers, and the UI navigates or resets at once while the
// invalidated queries refetch in the background (ADR 0030). A failed
// refetch keeps the old data. After a delete, the refetch replaces a fetch
// under way, whose answer may be from before the change. After a 404, that
// fetch finishes first, since a page's load may be waiting for it
// (invalidateKey, ADR 0072).

export function useCreateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createLearningCard,
    onMutate: () => rememberCurrentUser(queryClient),
    onSuccess: (card, _input, isStillCurrentUser) => {
      if (isStillCurrentUser()) {
        writeSavedCard(queryClient, { name: "card.created", data: card });
      }
    },
  });
}

export function useUpdateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: updateLearningCard,
    onMutate: () => rememberCurrentUser(queryClient),
    onSuccess: (card, _input, isStillCurrentUser) => {
      if (isStillCurrentUser()) {
        writeSavedCard(queryClient, { name: "card.updated", data: card });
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
      // Drop the deleted card's cache entry so it is not refetched into a 404.
      queryClient.removeQueries({ queryKey: lcardKeys.detail(id), exact: true });
      invalidateKey(queryClient, lcardKeys.lists(), { cancelFetches: true });
    },
    onError: (error, { id }) => invalidateIfNotFound(queryClient, error, id),
  });
}

// Writes the card a create or an update was answered with, given as the
// event the change causes. The event is written again after a fetch under
// way, and the detail only once, now: by the time that fetch ends, the card
// may have been deleted (ADR 0072).
function writeSavedCard(
  queryClient: QueryClient,
  event: Extract<CardEvent, { name: "card.created" | "card.updated" }>,
): void {
  writeEvent(queryClient, lcardsStream, event);
  setDetail(queryClient, event.data);
}

// A 404 from a write means the card was deleted elsewhere. The mutation
// still fails, so its error is shown (a toast, ADR 0041), and
// the card's queries refetch, so the list stops showing it and the card's
// pages show it as gone.
function invalidateIfNotFound(queryClient: QueryClient, error: Error, id: string): void {
  if (error instanceof ApiError && error.failure.kind === "http" && error.failure.status === 404) {
    invalidateKey(queryClient, lcardKeys.lists());
    invalidateKey(queryClient, lcardKeys.detail(id));
  }
}
