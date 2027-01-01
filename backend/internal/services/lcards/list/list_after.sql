-- $1 owner_id, $2 cursor, $3 limit plus one
-- The number comes from the same statement as the cards, so they have every
-- change up to it (ADR 0080). A page without cards is one row, with the number
-- alone.
SELECT latest.number, c.id, c.title, c.description, c.created_at, c.updated_at, c.change_number
FROM (
    SELECT coalesce(max(latest_change), 0) AS number
    FROM learning_card_counters
    WHERE owner_id = $1
) AS latest
LEFT JOIN LATERAL (
    SELECT id, title, description, created_at, updated_at, change_number
    FROM learning_cards
    WHERE owner_id = $1 AND id < $2 AND deleted_at IS NULL
    ORDER BY id DESC
    LIMIT $3
) AS c ON true
ORDER BY c.id DESC;
