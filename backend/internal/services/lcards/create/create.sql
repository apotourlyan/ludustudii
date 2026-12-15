-- $1 owner_id, $2 title, $3 description
INSERT INTO learning_cards (owner_id, title, description, created_at, updated_at)
VALUES ($1, $2, $3, now(), now())
RETURNING id, title, description, created_at, updated_at;
