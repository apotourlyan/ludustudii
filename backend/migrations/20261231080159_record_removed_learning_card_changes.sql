-- +goose Up
-- The highest number of the owner's deleted cards that are removed for good, or
-- 0. A client that knows no later change can't be told what it missed, and
-- reloads instead (ADR 0080).
ALTER TABLE learning_card_counters
    ADD COLUMN last_removed BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT learning_card_counters_last_removed_check
        CHECK (last_removed BETWEEN 0 AND last_change);

-- Serves the job that removes the cards deleted long ago.
CREATE INDEX learning_cards_deleted_at_idx ON learning_cards (deleted_at)
    WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX learning_cards_deleted_at_idx;
ALTER TABLE learning_card_counters DROP COLUMN last_removed;
