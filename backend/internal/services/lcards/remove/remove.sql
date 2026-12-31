-- $1 id, $2 owner_id, $3 change_number
-- The card is marked, not removed, so its owner's clients can ask what was
-- deleted; a job removes it later (ADR 0080).
UPDATE learning_cards
SET deleted_at = now(), updated_at = now(), change_number = $3
WHERE id = $1 AND owner_id = $2 AND deleted_at IS NULL;
