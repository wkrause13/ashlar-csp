-- Change start_ms and end_ms from integer (int4) to bigint (int8)
-- to support calls longer than ~35 minutes (where ms values exceed int32 max)

ALTER TABLE interaction_chunks
  ALTER COLUMN start_ms TYPE bigint,
  ALTER COLUMN end_ms TYPE bigint;
