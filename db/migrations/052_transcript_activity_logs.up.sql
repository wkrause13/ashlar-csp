ALTER TABLE activity_types
    ADD COLUMN IF NOT EXISTS system_type TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_activity_types_system_type
    ON activity_types(system_type)
    WHERE system_type IS NOT NULL;

WITH canonical_transcript AS (
    SELECT id
    FROM activity_types
    WHERE lower(name) = 'transcript'
    ORDER BY created_at ASC, id ASC
    LIMIT 1
)
UPDATE activity_types
SET system_type = 'transcript',
    is_active = TRUE,
    updated_at = NOW()
WHERE id IN (SELECT id FROM canonical_transcript)
  AND system_type IS NULL;

UPDATE activity_types
SET name = 'Transcript (legacy)',
    is_active = FALSE,
    updated_at = NOW()
WHERE lower(name) = 'transcript'
  AND system_type IS NULL;

INSERT INTO activity_types (
    name,
    description,
    default_content,
    custom_fields,
    icon,
    color,
    system_type,
    is_active
) VALUES (
    'Transcript',
    'System-backed transcript activity type',
    NULL,
    '[]'::jsonb,
    'file-text',
    'gray',
    'transcript',
    TRUE
) ON CONFLICT DO NOTHING;

ALTER TABLE activity_types
    ADD CONSTRAINT activity_types_no_user_transcript_name_check
    CHECK (system_type = 'transcript' OR lower(name) <> 'transcript');

CREATE TABLE IF NOT EXISTS activity_log_transcripts (
    activity_log_id uuid PRIMARY KEY REFERENCES activity_logs(id) ON DELETE CASCADE,
    processing_status text NOT NULL DEFAULT 'pending',
    parsed_transcript jsonb NOT NULL DEFAULT '[]'::jsonb,
    short_summary text,
    detailed_summary text,
    call_outline jsonb NOT NULL DEFAULT '[]'::jsonb,
    highlights jsonb NOT NULL DEFAULT '[]'::jsonb,
    action_items jsonb NOT NULL DEFAULT '[]'::jsonb,
    last_error text,
    processing_started_at timestamptz,
    processed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT activity_log_transcripts_processing_status_check
        CHECK (processing_status IN ('pending', 'processing', 'completed', 'failed'))
);

CREATE INDEX IF NOT EXISTS idx_activity_log_transcripts_pending
    ON activity_log_transcripts(updated_at ASC, activity_log_id ASC)
    WHERE processing_status = 'pending';
