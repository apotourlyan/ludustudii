-- $1 owner_id, $2 limit plus one
SELECT id, title, description, created_at, updated_at, change_number
FROM learning_cards
WHERE owner_id = $1 AND deleted_at IS NULL
ORDER BY id DESC
LIMIT $2;
