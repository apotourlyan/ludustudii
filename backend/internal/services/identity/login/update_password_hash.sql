-- $1 password_hash, $2 id
UPDATE users
SET password_hash = $1, updated_at = now()
WHERE id = $2;
