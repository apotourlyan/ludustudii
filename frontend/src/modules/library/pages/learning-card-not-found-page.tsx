import { Link } from "@tanstack/react-router";

import { Card, CardContent } from "@/shared/ui/card";

import { LEARNING_CARD_NOT_FOUND } from "../model/learning-card-error-message";

// Shown for a card ID that the server doesn't find, or that can't be one. A
// card the app knows was deleted has its own page, LearningCardDeletedPage.
export function LearningCardNotFoundPage() {
  return (
    <div className="mx-auto max-w-xl p-6">
      <h1 className="mb-6 text-xl font-semibold">Card not found</h1>
      <Card>
        <CardContent className="space-y-3">
          <p>{LEARNING_CARD_NOT_FOUND}</p>
          {/* Exact, so it isn't marked as the current page on the card's URL
              below it. */}
          <Link
            to="/library/cards"
            activeOptions={{ exact: true }}
            className="text-sm text-primary underline underline-offset-4"
          >
            Back to learning cards
          </Link>
        </CardContent>
      </Card>
    </div>
  );
}
