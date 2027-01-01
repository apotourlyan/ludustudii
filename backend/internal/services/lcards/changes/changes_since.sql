-- $1 owner_id, $2 since, $3 limit plus one
SELECT id, title, description, created_at, updated_at, change_number, deleted_at IS NOT NULL
FROM learning_cards
WHERE owner_id = $1 AND change_number > $2
ORDER BY change_number
LIMIT $3;
