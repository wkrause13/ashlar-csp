-- name: GetGongCallByID :one
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE id = $1
LIMIT 1;

-- name: GetGongCallByGongID :one
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE gong_call_id = $1
LIMIT 1;

-- name: ListGongCalls :many
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
ORDER BY started_at DESC NULLS LAST
LIMIT $1 OFFSET $2;

-- name: ListGongCallsByCompany :many
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE company_id = $1
ORDER BY started_at DESC NULLS LAST
LIMIT $2 OFFSET $3;

-- name: SearchGongCallsByCompany :many
-- Full-text search across title, brief, and transcript fields
-- Returns results ranked by relevance
SELECT
    id, gong_call_id, title, started_at, duration_seconds, direction, scope,
    media, language, url, brief, highlights, outline, action_items,
    primary_user_id, primary_user_email, primary_user_name, parties,
    company_id, raw, synced_at, created_at, updated_at, transcript,
    ai_summary, ai_summary_generated_at,
    ts_rank(search_vector, websearch_to_tsquery('english', $2)) as rank
FROM gong_calls
WHERE company_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, started_at DESC NULLS LAST
LIMIT $3 OFFSET $4;

-- name: CountSearchGongCallsByCompany :one
-- Count total matching results for a search query
SELECT COUNT(*)
FROM gong_calls
WHERE company_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2);

-- name: ListProcessedGongCallIDs :many
SELECT gong_call_id FROM gong_calls
WHERE started_at >= $1
ORDER BY started_at DESC;

-- name: UpsertGongCall :one
INSERT INTO gong_calls (
    gong_call_id, title, started_at, duration_seconds,
    direction, scope, media, language, url,
    brief, highlights, outline, action_items,
    primary_user_id, primary_user_email, primary_user_name, parties,
    company_id, raw, transcript, synced_at
)
VALUES (
    $1, $2, $3, $4,
    $5, $6, $7, $8, $9,
    $10, $11, $12, $13,
    $14, $15, $16, $17,
    $18, $19, $20, NOW()
)
ON CONFLICT (gong_call_id)
DO UPDATE SET
    title = EXCLUDED.title,
    started_at = EXCLUDED.started_at,
    duration_seconds = EXCLUDED.duration_seconds,
    direction = EXCLUDED.direction,
    scope = EXCLUDED.scope,
    media = EXCLUDED.media,
    language = EXCLUDED.language,
    url = EXCLUDED.url,
    brief = EXCLUDED.brief,
    highlights = EXCLUDED.highlights,
    outline = EXCLUDED.outline,
    action_items = EXCLUDED.action_items,
    primary_user_id = EXCLUDED.primary_user_id,
    primary_user_email = EXCLUDED.primary_user_email,
    primary_user_name = EXCLUDED.primary_user_name,
    parties = EXCLUDED.parties,
    company_id = COALESCE(EXCLUDED.company_id, gong_calls.company_id),
    raw = EXCLUDED.raw,
    transcript = EXCLUDED.transcript,
    synced_at = NOW()
RETURNING id, gong_call_id, title, started_at, duration_seconds, direction, scope,
          media, language, url, brief, highlights, outline, action_items,
          primary_user_id, primary_user_email, primary_user_name, parties,
          company_id, raw, synced_at, created_at, updated_at, transcript,
          ai_summary, ai_summary_generated_at;

-- name: CountGongCalls :one
SELECT COUNT(*) FROM gong_calls;

-- name: CountGongCallsByCompany :one
SELECT COUNT(*) FROM gong_calls
WHERE company_id = $1;

-- name: GetRecentGongCallsByCompany :many
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE company_id = $1
  AND started_at >= $2
ORDER BY started_at DESC
LIMIT $3;

-- name: UpdateGongCallSyncCursor :exec
INSERT INTO sync_cursors (object_name, last_modified_cursor, last_sync_at, records_synced)
VALUES ('GongCall', $1, NOW(), $2)
ON CONFLICT (object_name)
DO UPDATE SET
    last_modified_cursor = EXCLUDED.last_modified_cursor,
    last_sync_at = EXCLUDED.last_sync_at,
    records_synced = sync_cursors.records_synced + EXCLUDED.records_synced;

-- name: GetGongSyncCursor :one
SELECT * FROM sync_cursors
WHERE object_name = 'GongCall'
LIMIT 1;

-- name: UpdateGongCallAISummary :exec
-- Updates the AI-generated summary for a Gong call
UPDATE gong_calls
SET ai_summary = $2,
    ai_summary_generated_at = NOW(),
    updated_at = NOW()
WHERE id = $1;

-- name: ListGongCallsForAISummarization :many
-- Fetches Gong calls that have transcripts but no AI summary yet
-- Used for backfilling AI summaries
-- Supports optional date filtering via 'since' parameter
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, transcript, ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE transcript IS NOT NULL
  AND transcript != '[]'::jsonb
  AND (sqlc.narg('company_id')::uuid IS NULL OR company_id = sqlc.narg('company_id'))
  AND (sqlc.arg('only_missing')::boolean = false OR ai_summary IS NULL)
  AND (sqlc.narg('since')::timestamptz IS NULL OR started_at >= sqlc.narg('since'))
ORDER BY started_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountGongCallsForAISummarization :one
-- Counts Gong calls that need AI summarization
SELECT COUNT(*)
FROM gong_calls
WHERE transcript IS NOT NULL
  AND transcript != '[]'::jsonb
  AND (sqlc.narg('company_id')::uuid IS NULL OR company_id = sqlc.narg('company_id'))
  AND (sqlc.arg('only_missing')::boolean = false OR ai_summary IS NULL)
  AND (sqlc.narg('since')::timestamptz IS NULL OR started_at >= sqlc.narg('since'));

-- name: ListGongCallsWithoutCompanyID :many
-- Lists Gong calls that don't have a company_id but have parties data
-- Used for retroactively linking calls to companies
SELECT id, gong_call_id, title, started_at, parties
FROM gong_calls
WHERE company_id IS NULL
  AND parties IS NOT NULL
ORDER BY started_at DESC;

-- name: LinkGongCallToCompany :exec
-- Retroactively links a Gong call to a company
UPDATE gong_calls
SET company_id = $2,
    updated_at = NOW()
WHERE id = $1
  AND company_id IS NULL;
