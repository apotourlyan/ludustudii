-- $1 before, $2 limit
-- Locks the counters of the owners of the cards deleted longest ago, before
-- those cards are touched, as every write does, and in the order of their IDs,
-- so neither a write nor another run can deadlock with this one (ADR 0080).
SELECT owner_id
FROM learning_card_counters
WHERE owner_id IN (
    SELECT owner_id
    FROM (
        SELECT owner_id
        FROM learning_cards
        WHERE deleted_at < $1
        ORDER BY deleted_at
        LIMIT $2
    ) AS oldest
)
ORDER BY owner_id
FOR UPDATE;
