-- $1 owner_id
-- The row stays locked until the commit, so the owner's changes commit in the
-- order of their numbers (ADR 0080). An owner without one never had a card.
UPDATE learning_card_counters
SET latest_change = latest_change + 1, updated_at = now()
WHERE owner_id = $1
RETURNING latest_change;
