-- $1 id, $2 user_id
SELECT expires_at
FROM sessions
WHERE id = $1 AND user_id = $2;
