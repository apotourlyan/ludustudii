-- $1 before, $2 owner IDs, $3 limit
-- Removes the owners' cards deleted longest ago, and records the highest
-- number removed per owner, for the clients that know no later change.
WITH removed AS (
    DELETE FROM learning_cards
    WHERE id IN (
        SELECT id
        FROM learning_cards
        WHERE deleted_at < $1 AND owner_id = ANY($2::uuid[])
        ORDER BY deleted_at
        LIMIT $3
    )
    RETURNING owner_id, change_number
), highest AS (
    SELECT owner_id, max(change_number) AS number
    FROM removed
    GROUP BY owner_id
)
UPDATE learning_card_counters
SET last_removed = greatest(last_removed, highest.number), updated_at = now()
FROM highest
WHERE learning_card_counters.owner_id = highest.owner_id;
