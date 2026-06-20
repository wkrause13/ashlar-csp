-- Rollback: multiply by 1000 to restore original (incorrect) values
-- Only use this if you need to rollback AND haven't fixed the chunker code

UPDATE interaction_chunks
SET
    start_ms = start_ms * 1000,
    end_ms = end_ms * 1000,
    updated_at = NOW()
WHERE source_type = 'gong_call'
  AND (start_ms IS NOT NULL OR end_ms IS NOT NULL);
