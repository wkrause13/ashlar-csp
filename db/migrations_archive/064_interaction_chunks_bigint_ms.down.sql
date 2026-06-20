-- Revert start_ms and end_ms back to integer
-- Note: This may fail if there are values > 2147483647

ALTER TABLE interaction_chunks
  ALTER COLUMN start_ms TYPE integer,
  ALTER COLUMN end_ms TYPE integer;
