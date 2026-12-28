import { createFileRoute } from "@tanstack/react-router";

import {
  LearningCardNotFoundPage,
  LearningCardPage,
  loadLearningCardPage,
} from "@/modules/library";

export const Route = createFileRoute("/_authenticated/library/cards/$cardId/")({
  loader: ({ context: { queryClient }, params: { cardId } }) =>
    loadLearningCardPage(queryClient, cardId),
  // Each card has a page of its own, so nothing of one, such as an open
  // dialog, stays over another.
  remountDeps: ({ params }) => params,
  component: LearningCardRoute,
  notFoundComponent: LearningCardNotFoundPage,
});

function LearningCardRoute() {
  const { cardId } = Route.useParams();

  return <LearningCardPage cardId={cardId} />;
}
