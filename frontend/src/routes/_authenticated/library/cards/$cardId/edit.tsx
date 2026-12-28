import { createFileRoute } from "@tanstack/react-router";

import {
  LearningCardEditPage,
  LearningCardNotFoundPage,
  loadLearningCardEditPage,
} from "@/modules/library";

export const Route = createFileRoute("/_authenticated/library/cards/$cardId/edit")({
  loader: ({ context: { queryClient }, params: { cardId } }) =>
    loadLearningCardEditPage(queryClient, cardId),
  // Each card has a page of its own, so nothing typed for one shows in
  // another's form.
  remountDeps: ({ params }) => params,
  component: LearningCardEditRoute,
  notFoundComponent: LearningCardNotFoundPage,
});

function LearningCardEditRoute() {
  const { cardId } = Route.useParams();

  return <LearningCardEditPage cardId={cardId} />;
}
