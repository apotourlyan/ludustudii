import { useSuspenseQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";

import { DELETED_CARD, lcardQueries } from "@/api/lcards";
import { notifySuccess } from "@/shared/lib/notify";
import { useNavigationWatch } from "@/shared/lib/use-navigation-watch";

import {
  LearningCardDeleteButton,
  LearningCardEditLink,
} from "../components/learning-card-actions";
import { LearningCardDisplay } from "../components/learning-card-display";
import { LearningCardDeletedPage } from "./learning-card-deleted-page";
import { LearningCardNotFoundPage } from "./learning-card-not-found-page";
import { isMissingCard } from "./learning-card-page.load";

// One learning card, its title the page's heading. Reads what
// loadLearningCardPage, in learning-card-page.load.ts, fills; a missing card
// never reaches it. A card deleted while its page is open, here or elsewhere,
// is marked deleted in the cache, and the page shows so (ADR 0072). A
// deletion the app never heard of, while the event stream was down, shows
// when the card is next refetched, into a 404: the query keeps the card it
// had, and the page shows the route's not-found page instead, as if it had
// loaded without it. It renders that page rather than throwing notFound(),
// which React warns about after a suspending read.
//
// The card sits where the preview does on the edit page, in the first of
// the same two columns, below a row as tall as that page's heading, so
// opening the editor doesn't move it. The row holds the link to a new
// card, at the card's right edge.
export function LearningCardPage({ cardId }: { cardId: string }) {
  const { data: card, error } = useSuspenseQuery(lcardQueries.detail(cardId));
  const navigate = useNavigate();
  const navigationWatch = useNavigationWatch();
  if (card === DELETED_CARD) {
    return <LearningCardDeletedPage />;
  }
  if (isMissingCard(error)) {
    return <LearningCardNotFoundPage />;
  }

  // The card is gone, and this page shows so until the list opens. The list
  // replaces it in the history, so Back doesn't show "Card deleted".
  // Someone who has gone to another page since confirming stays there, and a
  // toast tells them that the card was deleted (ADR 0076).
  function handleDeleted() {
    if (navigationWatch.hasNavigatedAway()) {
      notifySuccess("Card deleted");
      return;
    }
    void navigate({ to: "/library/cards", replace: true });
  }

  return (
    <div className="mx-auto max-w-6xl p-6">
      <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
        <div className="min-w-0">
          <div className="mb-6 flex min-h-7 items-center justify-end">
            <Link
              to="/library/cards/new"
              className="text-sm text-primary underline underline-offset-4"
            >
              Add card
            </Link>
          </div>
          <LearningCardDisplay
            card={card}
            titleIsPageHeading
            actions={
              <div className="flex gap-2">
                <LearningCardEditLink card={card} />
                <LearningCardDeleteButton
                  card={card}
                  onDeleteStart={navigationWatch.start}
                  onDeleted={handleDeleted}
                />
              </div>
            }
          />
        </div>
      </div>
    </div>
  );
}
