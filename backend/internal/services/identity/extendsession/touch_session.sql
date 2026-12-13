-- $1 id, $2 last_seen_at, $3 expires_at
-- The last_seen_at < $2 guard keeps a slower concurrent request, which read
-- the session earlier and touches it with an earlier time, from moving its
-- last use, and so its expiry, backwards.
UPDATE sessions
SET last_seen_at = $2, expires_at = $3, updated_at = now()
WHERE id = $1 AND last_seen_at < $2;
