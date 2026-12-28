import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { applyEvent } from "../events";
import { ApiError } from "../http";
import { currentUserId, isCurrentUser } from "../identity";
import { lcardsStream, setDetail, type CardEvent } from "./events";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A mutation that succeeds applies the server's answer to the cache,
// whether or not the event stream is connected, and no request follows. The
// cache changes as the change's event would change it (events.ts), and a
// saved card's detail is made if it isn't loaded, so its page opens at once.
// The event reaches this tab as well, before the answer or after it, and
// whichever comes second changes nothing. The answer is applied only while
// the user who sent the request is logged in: a logout clears the cache, and
// the request goes on (ADR 0072).
//
// A 404 not_found to a save or a delete says that the card was deleted
// elsewhere, and is applied as that deletion, under the same rules. The
// mutation still fails, so its error is shown (a toast, ADR 0041). Any other
// failure changes nothing.

// What a mutation keeps from when it sends its request until the answer.
interface MutationContext {
  // Who was logged in then, or undefined when nobody was.
  senderId: string | undefined;
}

export function useCreateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createLearningCard,
    onMutate: (): MutationContext => ({ senderId: currentUserId(queryClient) }),
    onSuccess: (card, _input, { senderId }) => {
      if (isCurrentUser(queryClient, senderId)) {
        applySavedCard(queryClient, { name: "card.created", data: card });
      }
    },
  });
}

export function useUpdateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: updateLearningCard,
    onMutate: (): MutationContext => ({ senderId: currentUserId(queryClient) }),
    onSuccess: (card, _input, { senderId }) => {
      if (isCurrentUser(queryClient, senderId)) {
        applySavedCard(queryClient, { name: "card.updated", data: card });
      }
    },
    onError: (error, { id }, context) => {
      if (isNotFound(error) && isCurrentUser(queryClient, context?.senderId)) {
        applyDeletedCard(queryClient, id);
      }
    },
  });
}

export function useDeleteLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: deleteLearningCard,
    onMutate: (): MutationContext => ({ senderId: currentUserId(queryClient) }),
    onSuccess: (_data, { id }, { senderId }) => {
      if (isCurrentUser(queryClient, senderId)) {
        applyDeletedCard(queryClient, id);
      }
    },
    onError: (error, { id }, context) => {
      if (isNotFound(error) && isCurrentUser(queryClient, context?.senderId)) {
        applyDeletedCard(queryClient, id);
      }
    },
  });
}

// Applies the card a create or an update was answered with, given as the
// event the change causes. The event is applied again after a fetch under
// way, and the detail is set only once, now: by the time that fetch ends,
// the card may have been deleted (ADR 0072).
function applySavedCard(
  queryClient: QueryClient,
  event: Extract<CardEvent, { name: "card.created" | "card.updated" }>,
): void {
  applyEvent(queryClient, lcardsStream, event);
  setDetail(queryClient, event.data);
}

// Applies the card's deletion, by this tab or, as a 404 says, elsewhere.
function applyDeletedCard(queryClient: QueryClient, id: string): void {
  applyEvent(queryClient, lcardsStream, { name: "card.deleted", data: { id } });
}

// Whether the API answered that the card is gone. A 404 without the API's
// code, such as a proxy's, says nothing about the card, and a deletion's mark
// is final (ADR 0072).
function isNotFound(error: Error): boolean {
  return (
    error instanceof ApiError &&
    error.failure.kind === "http" &&
    error.failure.status === 404 &&
    error.failure.code === "not_found"
  );
}
