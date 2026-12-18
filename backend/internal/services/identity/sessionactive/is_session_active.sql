-- $1 id, $2 user_id, $3 now
SELECT EXISTS (
    SELECT 1
    FROM sessions
    WHERE id = $1 AND user_id = $2 AND expires_at > $3
);
