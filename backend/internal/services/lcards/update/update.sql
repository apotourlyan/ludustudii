-- $1 title, $2 description, $3 id, $4 owner_id, $5 change_number
UPDATE learning_cards
SET title = $1, description = $2, updated_at = now(), change_number = $5
WHERE id = $3 AND owner_id = $4 AND deleted_at IS NULL
RETURNING id, title, description, created_at, updated_at, change_number;
