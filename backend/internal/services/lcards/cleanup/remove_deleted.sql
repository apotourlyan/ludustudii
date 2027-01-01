-- $1 before, $2 owner IDs, $3 limit
-- Removes the owners' cards deleted longest ago, and records per owner the
-- number of the latest change whose card was removed, for the clients that
-- don't know of it.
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
SET latest_removed_change = greatest(latest_removed_change, highest.number), updated_at = now()
FROM highest
WHERE learning_card_counters.owner_id = highest.owner_id;
