-- $1 id, $2 owner_id
SELECT id, title, description, created_at, updated_at, change_number
FROM learning_cards
WHERE id = $1 AND owner_id = $2;
