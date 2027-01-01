-- +goose Up
-- A card belongs to the user who created it (ADR 0055). owner_id has no
-- foreign key to users: that table belongs to identity, and services don't
-- share foreign keys (ADR 0001).
CREATE TABLE learning_cards (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    owner_id    UUID NOT NULL,
    title       TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description TEXT NOT NULL CHECK (char_length(description) BETWEEN 1 AND 2000),
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    CONSTRAINT learning_cards_timestamps_check CHECK (updated_at >= created_at)
);

-- Serves the owner's list and its keyset cursor, both ordered by id within
-- one owner_id.
CREATE INDEX learning_cards_owner_id_id_idx ON learning_cards (owner_id, id);

-- +goose Down
DROP TABLE IF EXISTS learning_cards;
