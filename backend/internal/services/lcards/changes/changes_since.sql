-- $1 owner_id, $2 since, $3 limit plus one
-- The number comes from the same statement as the cards, so they have every
-- change up to it (ADR 0080). When no card changed, there's one row, with the
-- number alone.
SELECT latest.number, c.id, c.title, c.description, c.created_at, c.updated_at, c.change_number,
    c.deleted_at IS NOT NULL
FROM (
    SELECT coalesce(max(last_change), 0) AS number
    FROM learning_card_counters
    WHERE owner_id = $1
) AS latest
LEFT JOIN LATERAL (
    SELECT id, title, description, created_at, updated_at, change_number, deleted_at
    FROM learning_cards
    WHERE owner_id = $1 AND change_number > $2
    ORDER BY change_number
    LIMIT $3
) AS c ON true
ORDER BY c.change_number;
