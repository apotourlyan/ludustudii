import { Link } from "@tanstack/react-router";

import { Card, CardContent } from "@/shared/ui/card";

// Shown at a card's URLs, its page's and its editor's, once the app knows
// that the card was deleted, by this tab or elsewhere. A card that the
// server doesn't find has its own page, LearningCardNotFoundPage.
export function LearningCardDeletedPage() {
  return (
    <div className="mx-auto max-w-xl p-6">
      <h1 className="mb-6 text-xl font-semibold">Card deleted</h1>
      <Card>
        <CardContent className="space-y-3">
          <p>This card has been deleted.</p>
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
