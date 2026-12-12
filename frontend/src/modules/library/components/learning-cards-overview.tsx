import type { LearningCard } from "@/api/lcards";
import type { CollectionView } from "@/shared/lib/collection-view";

import { LearningCardGrid } from "./learning-card-grid";
import { LearningCardList } from "./learning-card-list";

// The cards in the overview's view, `view`, as of `now`, or the empty state
// when there are none. The list and the grid start at
// initialScrollOffset, and call loadMore, given while more cards follow
// the ones in `cards`, as they near their end.
export function LearningCardsOverview({
  cards,
  view,
  now,
  initialScrollOffset,
  loadMore,
}: {
  cards: LearningCard[];
  view: CollectionView;
  now: number;
  initialScrollOffset: number;
  loadMore?: () => void;
}) {
  if (cards.length === 0) {
    return <LearningCardsEmptyState />;
  }

  const CardsViewComponent = view === "list" ? LearningCardList : LearningCardGrid;

  return (
    <CardsViewComponent
      cards={cards}
      now={now}
      initialScrollOffset={initialScrollOffset}
      loadMore={loadMore}
    />
  );
}

// What the overview shows before there are any cards.
function LearningCardsEmptyState() {
  return <p className="text-muted-foreground">No learning cards yet. Add a card to get started.</p>;
}
