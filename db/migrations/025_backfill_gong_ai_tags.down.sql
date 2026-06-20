-- Remove gong-ai tag from Gong tasks (reverse of backfill)
-- Note: This removes the tag but doesn't restore original NULL values

UPDATE tasks
SET tags = array_remove(tags, 'gong-ai'),
updated_at = NOW()
WHERE source = 'gong' AND 'gong-ai' = ANY(tags);
