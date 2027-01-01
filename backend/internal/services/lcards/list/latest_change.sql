-- $1 owner_id
SELECT latest_change
FROM learning_card_counters
WHERE owner_id = $1;
