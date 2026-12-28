import { errorMessage, type FailureWording } from "@/shared/lib/error-message";

// What the user reads about a card that doesn't exist.
export const LEARNING_CARD_NOT_FOUND = "This card doesn't exist. It may have been deleted.";

// What a failure means for a learning card. Failures that aren't about the
// card, such as the network, get the shared wording, and so does a 404
// without the API's code, such as a proxy's, which says nothing about the
// card (ADR 0072).
const cardFailureWording: FailureWording = (failure) => {
  if (failure.status === 404 && failure.code === "not_found") {
    return LEARNING_CARD_NOT_FOUND;
  }
  return undefined;
};

// The user-facing text for a failed request about a card, phrased to follow
// "trying to" (see errorMessage), or undefined when there is nothing to
// say, for a session that ended.
export function learningCardErrorMessage(error: unknown, action: string): string | undefined {
  return errorMessage(error, action, cardFailureWording);
}
