import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { writeEvent } from "../events";
import { ApiError } from "../http";
import { rememberCurrentUser } from "../identity";
import { lcardsStream, setDetail, type CardEvent } from "./events";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A mutation that succeeds writes the server's answer into the cache,
// whether or not the event stream is connected, and no request follows. The
// cache changes as the change's event would change it (events.ts), and a
// saved card's detail is made if it isn't loaded, so its page opens at once.
// The event reaches this tab as well, before the answer or after it, and
// whichever comes second changes nothing. The answer is written only while
// the user who sent the request is logged in: a logout clears the cache, and
// the request goes on (ADR 0072).
//
// A 404 to a save or a delete says that the card was deleted elsewhere, and
// is written as that deletion, under the same rules. The mutation still
// fails, so its error is shown (a toast, ADR 0041). Any other failure changes
// nothing.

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
    onError: (error, { id }, isStillCurrentUser) => {
      if (isNotFound(error) && isStillCurrentUser?.()) {
        writeDeletion(queryClient, id);
      }
    },
  });
}

export function useDeleteLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: deleteLearningCard,
    onMutate: () => rememberCurrentUser(queryClient),
    onSuccess: (_data, { id }, isStillCurrentUser) => {
      if (isStillCurrentUser()) {
        writeDeletion(queryClient, id);
      }
    },
    onError: (error, { id }, isStillCurrentUser) => {
      if (isNotFound(error) && isStillCurrentUser?.()) {
        writeDeletion(queryClient, id);
      }
    },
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

// Writes that the card was deleted, by this tab or, as a 404 says, elsewhere.
function writeDeletion(queryClient: QueryClient, id: string): void {
  writeEvent(queryClient, lcardsStream, { name: "card.deleted", data: { id } });
}

function isNotFound(error: Error): boolean {
  return error instanceof ApiError && error.failure.kind === "http" && error.failure.status === 404;
}
