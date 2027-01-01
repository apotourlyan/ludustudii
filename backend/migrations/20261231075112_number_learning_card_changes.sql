-- +goose Up
-- Every change to an owner's cards takes the next number (ADR 0080).
-- latest_change is the number of the owner's latest change. The row is locked
-- from when a write takes its number until the write commits, so the owner's
-- changes commit in the order of their numbers. updated_at isn't checked
-- against created_at: a write that started before the one that made the row
-- can update it after.
--
-- latest_removed_change is the number of the owner's latest change whose card
-- the cleanup job removed for good, or 0. A client that doesn't know of that
-- change can't be told what it missed, and reloads instead.
CREATE TABLE learning_card_counters (
    owner_id              UUID PRIMARY KEY,
    latest_change         BIGINT NOT NULL CHECK (latest_change > 0),
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL,
    latest_removed_change BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT learning_card_counters_latest_removed_change_check
        CHECK (latest_removed_change BETWEEN 0 AND latest_change)
);

-- change_number is the number of the card's last change. It has no default, so
-- this fails on a database that has cards, which has to be recreated.
--
-- deleted_at is when the card was deleted, or NULL. A deleted card stays for a
-- while with the number of its deletion, so a client can hear of it. Every
-- query on cards leaves it out, except those that are about deleted cards.
--
-- No two changes of an owner share a number. The constraint's index serves the
-- owner's changes after a number, in order.
ALTER TABLE learning_cards
    ADD COLUMN change_number BIGINT NOT NULL CHECK (change_number > 0),
    ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT learning_cards_owner_id_change_number_key UNIQUE (owner_id, change_number);

-- Serves the job that removes the cards deleted long ago.
CREATE INDEX learning_cards_deleted_at_idx ON learning_cards (deleted_at)
    WHERE deleted_at IS NOT NULL;

-- +goose Down
-- Without deleted_at, the deleted cards that are still there show again.
DROP INDEX learning_cards_deleted_at_idx;
ALTER TABLE learning_cards
    DROP CONSTRAINT learning_cards_owner_id_change_number_key,
    DROP COLUMN deleted_at,
    DROP COLUMN change_number;
DROP TABLE learning_card_counters;
