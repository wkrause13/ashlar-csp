DROP INDEX IF EXISTS idx_activity_log_transcripts_pending;
DROP TABLE IF EXISTS activity_log_transcripts;

ALTER TABLE activity_types
    DROP CONSTRAINT IF EXISTS activity_types_no_user_transcript_name_check;

UPDATE activity_types
SET system_type = NULL,
    is_active = TRUE,
    updated_at = NOW()
WHERE system_type = 'transcript';

DROP INDEX IF EXISTS idx_activity_types_system_type;
ALTER TABLE activity_types
    DROP COLUMN IF EXISTS system_type;
