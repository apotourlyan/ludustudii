import { createFileRoute } from "@tanstack/react-router";

import { LearningCardNewPage } from "@/modules/library";

export const Route = createFileRoute("/_authenticated/library/cards/new")({
  component: LearningCardNewPage,
});
