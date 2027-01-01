-- $1 owner_id, $2 title, $3 description
-- The counter comes first: its row stays locked until the commit, so the
-- owner's changes commit in the order of their numbers (ADR 0080).
WITH counter AS (
    INSERT INTO learning_card_counters (owner_id, latest_change, created_at, updated_at)
    VALUES ($1, 1, now(), now())
    ON CONFLICT (owner_id) DO UPDATE
    SET latest_change = learning_card_counters.latest_change + 1, updated_at = now()
    RETURNING latest_change
)
INSERT INTO learning_cards (owner_id, title, description, created_at, updated_at, change_number)
SELECT $1, $2, $3, now(), now(), latest_change
FROM counter
RETURNING id, title, description, created_at, updated_at, change_number;
