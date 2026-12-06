-- +goose Up
-- A card belongs to the user who created it (ADR 0055). The existing cards
-- have no owner to give them, and nothing deployed holds cards, so they go
-- before the NOT NULL column arrives.
DELETE FROM learning_cards;

-- No foreign key to users: that table belongs to identity, and services
-- don't share foreign keys (ADR 0001).
ALTER TABLE learning_cards ADD COLUMN owner_id UUID NOT NULL;

-- Serves the owner's list and its keyset cursor, both ordered by id within
-- one owner_id.
CREATE INDEX learning_cards_owner_id_id_idx ON learning_cards (owner_id, id);

-- +goose Down
DROP INDEX IF EXISTS learning_cards_owner_id_id_idx;
ALTER TABLE learning_cards DROP COLUMN IF EXISTS owner_id;
