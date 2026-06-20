-- Fix inflated start_ms/end_ms values for gong_call chunks
-- The Gong API returns timestamps in milliseconds, but chunker.go was
-- multiplying by 1000 (incorrectly assuming seconds). This resulted in
-- values that are 1000x too large.
--
-- This migration divides by 1000 to correct the values.

UPDATE interaction_chunks
SET
    start_ms = start_ms / 1000,
    end_ms = end_ms / 1000,
    updated_at = NOW()
WHERE source_type = 'gong_call'
  AND (start_ms IS NOT NULL OR end_ms IS NOT NULL);
