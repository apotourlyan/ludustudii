-- $1 id, $2 owner_id
DELETE FROM learning_cards
WHERE id = $1 AND owner_id = $2;
