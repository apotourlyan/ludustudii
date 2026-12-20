import type { QueryClient } from "@tanstack/react-query";
import { notFound } from "@tanstack/react-router";

import { ApiError } from "@/api/http";
import { lcardQueries } from "@/api/lcards";

// Fills what LearningCardPage reads: the card. Its route's loader calls it.
// Fills the query cache without returning the data, so the router keeps no
// second copy as loaderData. A missing card becomes the route's not-found
// page, LearningCardNotFoundPage. Like every load file, it imports no UI: the
// router keeps loaders in the initial bundle, so UI here would load up front
// (ADR 0036).
export async function loadLearningCardPage(
  queryClient: QueryClient,
  cardId: string,
): Promise<void> {
  try {
    await queryClient.query(lcardQueries.detail(cardId));
  } catch (error) {
    // A missing card can't be retried into existence, so it isn't an error.
    if (isMissingCard(error)) {
      throw notFound();
    }
    throw error;
  }
}

// Whether the card's GET failed because there's no such card: a 404, or a
// 400, which for this GET can only mean a malformed card ID in the path.
export function isMissingCard(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.failure.kind === "http" &&
    (error.failure.status === 400 || error.failure.status === 404)
  );
}
