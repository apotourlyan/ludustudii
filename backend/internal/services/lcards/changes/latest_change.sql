-- $1 owner_id
-- With the highest number of a deleted card that was removed for good.
SELECT latest_change, last_removed
FROM learning_card_counters
WHERE owner_id = $1;
