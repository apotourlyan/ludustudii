-- $1 token_hash
-- It returns the deleted session's ID and user, for the streams to end.
DELETE FROM sessions
WHERE token_hash = $1
RETURNING id, user_id;
