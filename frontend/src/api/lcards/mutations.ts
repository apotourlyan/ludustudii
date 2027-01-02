import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { sessionClient } from "@/session";

import { applyEvent, applyWrite } from "../events";
import { ApiError } from "../http";
import { lcardsStream, markDeleted, setDetail, type CardEvent } from "./events";
import { lcardKeys } from "./queries";
import { createLearningCard, deleteLearningCard, updateLearningCard } from "./requests";

// A mutation that succeeds applies the server's answer to the cache,
// whether or not the event stream is connected, and no request follows. The
// cache changes as the change's event would change it (events.ts), and a
// saved card's detail is made if it isn't loaded, so its page opens at once.
// The event reaches this tab as well, before the answer or after it, and
// whichever comes second changes nothing. The answer is applied only if the
// user who sent the request is the one logged in when it comes: a logout
// clears the cache, and the request goes on (ADR 0072). So a mutation's
// context, which it makes as it sends the request, is a watch for a change of
// user (ADR 0075).
//
// A 404 not_found to a save or a delete says that the card was deleted
// elsewhere, but not the deletion's number: the card is marked deleted at
// once, with no event (ADR 0081), if the user is still the same one. The
// mutation still fails, so its error is shown (a toast, ADR 0041). Any other
// failure changes nothing.

export function useCreateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createLearningCard,
    onMutate: () => sessionClient.watchForUserChange(),
    onSuccess: (card, _input, hasUserChanged) => {
      if (!hasUserChanged()) {
        applySavedCard(queryClient, { name: "card.created", data: card });
      }
    },
  });
}

export function useUpdateLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: updateLearningCard,
    onMutate: () => sessionClient.watchForUserChange(),
    onSuccess: (card, _input, hasUserChanged) => {
      if (!hasUserChanged()) {
        applySavedCard(queryClient, { name: "card.updated", data: card });
      }
    },
    onError: (error, { id }, hasUserChanged) => {
      if (isNotFound(error) && hasUserChanged?.() === false) {
        applyNotFound(queryClient, id);
      }
    },
  });
}

export function useDeleteLearningCard() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: deleteLearningCard,
    onMutate: () => sessionClient.watchForUserChange(),
    onSuccess: (deleted, _input, hasUserChanged) => {
      if (!hasUserChanged()) {
        applyEvent(queryClient, lcardsStream, { name: "card.deleted", data: deleted });
      }
    },
    onError: (error, { id }, hasUserChanged) => {
      if (isNotFound(error) && hasUserChanged?.() === false) {
        applyNotFound(queryClient, id);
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

// Applies a 404 to a save or a delete of the card: it was deleted elsewhere.
function applyNotFound(queryClient: QueryClient, id: string): void {
  applyWrite(queryClient, lcardKeys.all, () => markDeleted(queryClient, id));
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
