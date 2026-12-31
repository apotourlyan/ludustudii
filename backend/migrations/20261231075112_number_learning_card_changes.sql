-- +goose Up
-- Every change to an owner's cards takes the next number (ADR 0080).
-- last_change is the number of the owner's latest change. The row is locked
-- from when a write takes its number until the write commits, so the owner's
-- changes commit in the order of their numbers. updated_at isn't checked
-- against created_at: a write that started before the one that made the row
-- can update it after.
CREATE TABLE learning_card_counters (
    owner_id    UUID PRIMARY KEY,
    last_change BIGINT NOT NULL CHECK (last_change > 0),
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL
);

-- The number of the card's last change. The cards there are get theirs in
-- the order they were created. Numbering them changes nothing a user sees, so
-- it leaves updated_at as it was.
ALTER TABLE learning_cards ADD COLUMN change_number BIGINT CHECK (change_number > 0);
UPDATE learning_cards SET change_number = numbered.number
FROM (
    SELECT id, row_number() OVER (PARTITION BY owner_id ORDER BY id) AS number
    FROM learning_cards
) AS numbered
WHERE learning_cards.id = numbered.id;
ALTER TABLE learning_cards ALTER COLUMN change_number SET NOT NULL;

INSERT INTO learning_card_counters (owner_id, last_change, created_at, updated_at)
SELECT owner_id, max(change_number), now(), now()
FROM learning_cards
GROUP BY owner_id;

-- No two changes of an owner share a number. Its index serves the owner's
-- changes after a number, in order.
ALTER TABLE learning_cards
    ADD CONSTRAINT learning_cards_owner_id_change_number_key UNIQUE (owner_id, change_number);

-- +goose Down
ALTER TABLE learning_cards DROP COLUMN IF EXISTS change_number;
DROP TABLE IF EXISTS learning_card_counters;
