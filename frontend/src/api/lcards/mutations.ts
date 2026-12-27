import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { writeEvent } from "../events";
import { ApiError } from "../http";
import { rememberCurrentUser } from "../identity";
import { invalidateKey } from "../invalidate";
import { lcardsStream, removeDetail, setDetail, type CardEvent } from "./events";
import { lcardKeys } from "./queries";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A mutation that succeeds writes the server's answer into the cache,
// whether or not the event stream is connected, and no request follows. The
// lists change as the change's event would change them (events.ts); a
// saved card goes into its detail too, so its page opens at once, and a
// deleted card's detail is removed. The event reaches this tab as well,
// before the answer or after it, and whichever comes second changes
// nothing. The answer is written only while the user who sent the request
// is logged in: a logout clears the cache, and the request goes on (ADR
// 0072).
//
// A 404 from a write invalidates the card's queries, since the card was
// deleted elsewhere. The mutations don't wait for the refetches that
// follow: they settle as soon as the server answers (ADR 0030), and a failed
// refetch keeps the old data. Any other failure changes nothing.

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
    onMutate: () => rememberCurrentUser(queryClient),
    onSuccess: (_data, { id }, isStillCurrentUser) => {
      if (isStillCurrentUser()) {
        writeEvent(queryClient, lcardsStream, { name: "card.deleted", data: { id } });
        removeDetail(queryClient, id);
      }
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
