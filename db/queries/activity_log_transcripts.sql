-- name: GetActivityLogTranscript :one
SELECT
    activity_log_id,
    processing_status,
    parsed_transcript,
    short_summary,
    detailed_summary,
    call_outline,
    highlights,
    action_items,
    last_error,
    processing_started_at,
    processed_at,
    created_at,
    updated_at
FROM activity_log_transcripts
WHERE activity_log_id = $1;

-- name: UpsertActivityLogTranscript :one
INSERT INTO activity_log_transcripts (
    activity_log_id,
    processing_status,
    parsed_transcript,
    short_summary,
    detailed_summary,
    call_outline,
    highlights,
    action_items,
    last_error,
    processing_started_at,
    processed_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
ON CONFLICT (activity_log_id)
DO UPDATE SET
    processing_status = EXCLUDED.processing_status,
    parsed_transcript = EXCLUDED.parsed_transcript,
    short_summary = EXCLUDED.short_summary,
    detailed_summary = EXCLUDED.detailed_summary,
    call_outline = EXCLUDED.call_outline,
    highlights = EXCLUDED.highlights,
    action_items = EXCLUDED.action_items,
    last_error = EXCLUDED.last_error,
    processing_started_at = EXCLUDED.processing_started_at,
    processed_at = EXCLUDED.processed_at,
    updated_at = NOW()
RETURNING
    activity_log_id,
    processing_status,
    parsed_transcript,
    short_summary,
    detailed_summary,
    call_outline,
    highlights,
    action_items,
    last_error,
    processing_started_at,
    processed_at,
    created_at,
    updated_at;

-- name: ListPendingActivityLogTranscripts :many
SELECT
    alt.activity_log_id,
    alt.processing_status,
    alt.parsed_transcript,
    alt.short_summary,
    alt.detailed_summary,
    alt.call_outline,
    alt.highlights,
    alt.action_items,
    alt.last_error,
    alt.processing_started_at,
    alt.processed_at,
    alt.created_at,
    alt.updated_at,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id
FROM activity_log_transcripts alt
JOIN activity_logs al ON al.id = alt.activity_log_id
WHERE alt.processing_status = 'pending'
   OR (
        alt.processing_status = 'processing'
        AND alt.processing_started_at IS NOT NULL
        AND alt.processing_started_at <= sqlc.arg(stale_before)
    )
ORDER BY
    CASE
        WHEN alt.processing_status = 'pending' THEN 0
        ELSE 1
    END ASC,
    alt.updated_at ASC,
    alt.activity_log_id ASC
LIMIT sqlc.arg(limit_val)::int OFFSET sqlc.arg(offset_val)::int;

-- name: UpdateActivityLogTranscriptProcessingStatus :one
UPDATE activity_log_transcripts
SET
    processing_status = $2,
    last_error = $3,
    processing_started_at = CASE
        WHEN $2 = 'processing' THEN NOW()
        ELSE processing_started_at
    END,
    processed_at = CASE
        WHEN $2 = 'completed' THEN NOW()
        WHEN $2 = 'failed' THEN NULL
        ELSE processed_at
    END,
    updated_at = NOW()
WHERE activity_log_id = $1
RETURNING
    activity_log_id,
    processing_status,
    parsed_transcript,
    short_summary,
    detailed_summary,
    call_outline,
    highlights,
    action_items,
    last_error,
    processing_started_at,
    processed_at,
    created_at,
    updated_at;

-- name: DeleteActivityLogTranscript :exec
DELETE FROM activity_log_transcripts
WHERE activity_log_id = $1;
