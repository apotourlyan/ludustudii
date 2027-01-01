-- $1 owner_id
-- With the number of the latest change whose card was removed for good.
SELECT latest_change, latest_removed_change
FROM learning_card_counters
WHERE owner_id = $1;
