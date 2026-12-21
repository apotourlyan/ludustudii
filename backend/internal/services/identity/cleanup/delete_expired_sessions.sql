-- $1 now
DELETE FROM sessions
WHERE expires_at <= $1
RETURNING user_id, id;
