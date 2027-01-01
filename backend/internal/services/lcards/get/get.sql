-- $1 id, $2 owner_id
SELECT c.id, c.title, c.description, c.created_at, c.updated_at, c.change_number,
    counter.latest_change
FROM learning_cards c
JOIN learning_card_counters counter ON counter.owner_id = c.owner_id
WHERE c.id = $1 AND c.owner_id = $2 AND c.deleted_at IS NULL;
