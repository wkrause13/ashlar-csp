-- Backfill gong-ai tag for existing Gong tasks
-- Tasks created from Gong calls should have the 'gong-ai' tag for UI badge display

UPDATE tasks
SET tags = CASE
    WHEN tags IS NULL THEN ARRAY['gong-ai']
    WHEN NOT ('gong-ai' = ANY(tags)) THEN array_append(tags, 'gong-ai')
    ELSE tags
END,
updated_at = NOW()
WHERE source = 'gong';
