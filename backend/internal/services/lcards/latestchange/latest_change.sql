-- $1 owner_id
SELECT last_change
FROM learning_card_counters
WHERE owner_id = $1;
