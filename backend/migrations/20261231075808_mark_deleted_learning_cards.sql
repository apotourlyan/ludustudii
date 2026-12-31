-- +goose Up
-- When the card was deleted, or NULL. A deleted card stays for a while with
-- the number of its deletion, so a client can hear of it (ADR 0080). Every
-- query on cards leaves it out, except those that are about deleted cards.
ALTER TABLE learning_cards ADD COLUMN deleted_at timestamptz;

-- +goose Down
-- Without the mark, a deleted card would come back.
DELETE FROM learning_cards WHERE deleted_at IS NOT NULL;
ALTER TABLE learning_cards DROP COLUMN deleted_at;
