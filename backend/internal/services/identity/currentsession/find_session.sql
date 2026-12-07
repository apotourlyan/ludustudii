-- $1 token_hash, $2 now
SELECT s.id, s.expires_at, s.created_at, u.id, u.email
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > $2;
