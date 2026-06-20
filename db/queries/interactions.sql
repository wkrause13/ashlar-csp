-- ============================================================================
-- Interactions table queries
-- ============================================================================

-- name: UpsertInteraction :one
INSERT INTO interactions (
    company_id,
    source_type,
    source_record_id,
    conversation_key,
    occurred_at,
    title,
    preview,
    metadata
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (source_type, source_record_id)
DO UPDATE SET
    company_id = EXCLUDED.company_id,
    conversation_key = EXCLUDED.conversation_key,
    occurred_at = EXCLUDED.occurred_at,
    title = EXCLUDED.title,
    preview = EXCLUDED.preview,
    metadata = EXCLUDED.metadata,
    updated_at = NOW()
RETURNING *;

-- name: GetInteractionByID :one
SELECT * FROM interactions
WHERE id = $1;

-- name: GetInteractionBySource :one
SELECT * FROM interactions
WHERE source_type = $1 AND source_record_id = $2;

-- name: ListInteractionsByCompany :many
SELECT 
    m.id, m.company_id, m.source_type, m.source_record_id, m.conversation_key, m.occurred_at, m.title, m.preview, m.metadata, m.created_at, m.updated_at, m.is_pinned,
    s.last_act as last_activity_at,
    s.first_act as first_activity_at,
    (s.any_pinned = 1) as is_group_pinned
FROM (
    SELECT DISTINCT ON (COALESCE(i2.conversation_key, i2.id::text))
        i2.id, i2.company_id, i2.source_type, i2.source_record_id, i2.conversation_key, i2.occurred_at, i2.title, i2.preview, i2.metadata, i2.created_at, i2.updated_at, i2.is_pinned
    FROM interactions i2
    WHERE i2.company_id = $1
    ORDER BY COALESCE(i2.conversation_key, i2.id::text), i2.occurred_at DESC
) m
JOIN (
    SELECT
        COALESCE(i.conversation_key, i.id::text) as conv_id,
        MAX(i.occurred_at) as last_act,
        MIN(i.occurred_at) as first_act,
        MAX(CASE WHEN i.is_pinned THEN 1 ELSE 0 END) as any_pinned
    FROM interactions i
    WHERE i.company_id = $1
    GROUP BY 1
) s ON COALESCE(m.conversation_key, m.id::text) = s.conv_id
ORDER BY
    s.any_pinned DESC,
    CASE WHEN $4::text = 'updated' THEN s.last_act END DESC,
    CASE WHEN $4::text = 'created' THEN s.first_act END DESC,
    m.occurred_at DESC
LIMIT $2 OFFSET $3;

-- name: ListInteractionsByCompanySince :many
SELECT 
    m.id, m.company_id, m.source_type, m.source_record_id, m.conversation_key, m.occurred_at, m.title, m.preview, m.metadata, m.created_at, m.updated_at, m.is_pinned,
    s.last_act as last_activity_at,
    s.first_act as first_activity_at,
    (s.any_pinned = 1) as is_group_pinned
FROM (
    SELECT DISTINCT ON (COALESCE(i2.conversation_key, i2.id::text))
        i2.id, i2.company_id, i2.source_type, i2.source_record_id, i2.conversation_key, i2.occurred_at, i2.title, i2.preview, i2.metadata, i2.created_at, i2.updated_at, i2.is_pinned
    FROM interactions i2
    WHERE i2.company_id = $1
    ORDER BY COALESCE(i2.conversation_key, i2.id::text), i2.occurred_at DESC
) m
JOIN (
    SELECT
        COALESCE(i.conversation_key, i.id::text) as conv_id,
        MAX(i.occurred_at) as last_act,
        MIN(i.occurred_at) as first_act,
        MAX(CASE WHEN i.is_pinned THEN 1 ELSE 0 END) as any_pinned
    FROM interactions i
    WHERE i.company_id = $1
    GROUP BY 1
    HAVING MAX(i.occurred_at) >= $2
) s ON COALESCE(m.conversation_key, m.id::text) = s.conv_id
ORDER BY
    s.any_pinned DESC,
    CASE WHEN $5::text = 'updated' THEN s.last_act END DESC,
    CASE WHEN $5::text = 'created' THEN s.first_act END DESC,
    m.occurred_at DESC
LIMIT $3 OFFSET $4;

-- name: CountInteractionsByCompany :one
SELECT COUNT(DISTINCT COALESCE(conversation_key, id::text)) FROM interactions
WHERE company_id = $1;

-- name: SetInteractionPinned :exec
-- Set or unset an interaction as pinned
UPDATE interactions
SET is_pinned = $2, updated_at = NOW()
WHERE id = $1;

-- name: GetInteractionPinnedStatus :one
-- Get the pinned status of an interaction
SELECT is_pinned FROM interactions
WHERE id = $1;

-- name: CountAllInteractions :one
SELECT COUNT(*) FROM interactions;

-- ============================================================================
-- Interaction chunks queries
-- ============================================================================

-- name: UpsertInteractionChunk :one
-- Note: Explicitly list columns to exclude search_vector/embedding (types not supported by sqlc)
INSERT INTO interaction_chunks (
    interaction_id,
    company_id,
    source_type,
    occurred_at,
    chunk_index,
    chunk_kind,
    start_ms,
    end_ms,
    speaker,
    title,
    content,
    content_hash,
    metadata,
    segments,
    external_token_count,
    total_token_count
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (interaction_id, chunk_index)
DO UPDATE SET
    content = EXCLUDED.content,
    content_hash = EXCLUDED.content_hash,
    title = EXCLUDED.title,
    metadata = EXCLUDED.metadata,
    segments = EXCLUDED.segments,
    external_token_count = EXCLUDED.external_token_count,
    total_token_count = EXCLUDED.total_token_count,
    updated_at = NOW()
RETURNING id, interaction_id, company_id, source_type, occurred_at, chunk_index,
          chunk_kind, start_ms, end_ms, speaker, title, content, content_hash,
          metadata, segments, external_token_count, total_token_count,
          embedding_model, embedded_at, sentiment, urgency, topics,
          created_at, updated_at;

-- name: GetInteractionChunks :many
SELECT * FROM interaction_chunks
WHERE interaction_id = $1
ORDER BY chunk_index ASC;

-- name: DeleteInteractionChunksByInteractionID :exec
DELETE FROM interaction_chunks
WHERE interaction_id = $1;

-- name: GetInteractionChunkByID :one
SELECT * FROM interaction_chunks
WHERE id = $1;

-- name: UpdateChunkEmbedding :exec
UPDATE interaction_chunks
SET embedding = $2,
    embedding_model = $3,
    embedded_at = NOW(),
    updated_at = NOW()
WHERE id = $1;

-- name: SearchChunksByFTS :many
SELECT ic.*,
       ts_rank(ic.search_vector, websearch_to_tsquery('english', $1)) AS rank
FROM interaction_chunks ic
WHERE ic.company_id = $2
  AND ic.search_vector @@ websearch_to_tsquery('english', $1)
ORDER BY rank DESC
LIMIT $3 OFFSET $4;

-- name: SearchChunksByFTSWithSourceType :many
SELECT ic.*,
       ts_rank(ic.search_vector, websearch_to_tsquery('english', $1)) AS rank
FROM interaction_chunks ic
WHERE ic.company_id = $2
  AND ic.source_type = $3
  AND ic.search_vector @@ websearch_to_tsquery('english', $1)
ORDER BY rank DESC
LIMIT $4 OFFSET $5;

-- name: FTSSearchSourceRecords :many
-- FTS search returning source_record_ids for activity filtering
-- Returns distinct source records matching the search query, grouped by source_type
-- Used as a fallback when vector search is not available
SELECT DISTINCT
    i.source_type,
    i.source_record_id,
    MAX(ts_rank(ic.search_vector, websearch_to_tsquery('english', $1))) AS rank
FROM interaction_chunks ic
JOIN interactions i ON ic.interaction_id = i.id
WHERE ic.company_id = $2
  AND ic.search_vector @@ websearch_to_tsquery('english', $1)
  AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
GROUP BY i.source_type, i.source_record_id
ORDER BY rank DESC
LIMIT $4;

-- name: ListChunksWithoutEmbedding :many
SELECT * FROM interaction_chunks
WHERE embedding IS NULL
ORDER BY created_at ASC
LIMIT $1;

-- name: ListChunksWithoutEmbeddingByCompany :many
SELECT * FROM interaction_chunks
WHERE embedding IS NULL
  AND company_id = $1
ORDER BY created_at ASC
LIMIT $2;

-- name: CountChunks :one
SELECT COUNT(*) FROM interaction_chunks;

-- name: CountChunksByCompany :one
SELECT COUNT(*) FROM interaction_chunks
WHERE company_id = $1;

-- name: CountChunksWithEmbedding :one
SELECT COUNT(*) FROM interaction_chunks
WHERE embedding IS NOT NULL;

-- ============================================================================
-- Interaction chunk jobs queries
-- ============================================================================

-- name: CreateChunkJob :one
INSERT INTO interaction_chunk_jobs (chunk_id, job_type, status)
VALUES ($1, $2, 'queued')
ON CONFLICT (chunk_id, job_type)
DO UPDATE SET
    status = CASE
        WHEN interaction_chunk_jobs.status = 'failed' THEN 'queued'
        ELSE interaction_chunk_jobs.status
    END,
    updated_at = NOW()
RETURNING *;

-- name: ForceRequeueChunkJob :one
-- Force re-queue a job regardless of current status (for backfill operations)
-- Must clear lock fields to ensure job is claimable by ClaimSentimentJobs
INSERT INTO interaction_chunk_jobs (chunk_id, job_type, status)
VALUES ($1, $2, 'queued')
ON CONFLICT (chunk_id, job_type)
DO UPDATE SET
    status = 'queued',
    attempts = 0,
    last_error = NULL,
    locked_at = NULL,
    locked_by = NULL,
    lock_expires_at = NULL,
    updated_at = NOW()
RETURNING *;

-- name: GetPendingChunkJobs :many
SELECT icj.*, ic.content, ic.title
FROM interaction_chunk_jobs icj
JOIN interaction_chunks ic ON icj.chunk_id = ic.id
WHERE icj.status = 'queued'
  AND icj.job_type = $1
ORDER BY icj.created_at ASC
LIMIT $2;

-- name: UpdateChunkJobStatus :exec
UPDATE interaction_chunk_jobs
SET status = $2,
    attempts = attempts + 1,
    last_error = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkChunkJobComplete :exec
UPDATE interaction_chunk_jobs
SET status = 'completed',
    attempts = attempts + 1,
    last_error = NULL,
    updated_at = NOW()
WHERE id = $1;

-- name: CountChunkJobsByStatus :one
SELECT COUNT(*) FROM interaction_chunk_jobs
WHERE status = $1;

-- ============================================================================
-- Backfill queries - for fetching source data
-- ============================================================================

-- name: ListActivityLogsForBackfill :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
-- Only returns records that don't already have an interaction
SELECT al.id, al.company_id, al.activity_type_id, al.subject, al.content,
       al.activity_date, al.custom_field_values, al.created_by_user_id,
       al.created_at, al.updated_at, at.name as activity_type_name
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
WHERE al.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR al.company_id = $1)
  AND ($2::timestamptz IS NULL OR al.activity_date >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'activity_log' AND i.source_record_id = al.id
  )
ORDER BY al.activity_date DESC
LIMIT $3 OFFSET $4;

-- name: ListGmailEmailsForBackfill :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
-- Only returns records that don't already have an interaction
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE company_id IS NOT NULL
  AND ($1::uuid IS NULL OR company_id = $1)
  AND ($2::timestamptz IS NULL OR received_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'gmail_email' AND i.source_record_id = gmail_emails.id
  )
ORDER BY received_at DESC
LIMIT $3 OFFSET $4;

-- name: ListZendeskCommentsForBackfill :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
-- Only returns records that don't already have an interaction
SELECT ztc.id, ztc.comment_id, ztc.ticket_id, ztc.author_id, ztc.author_name,
       ztc.author_email, ztc.body, ztc.html_body, ztc.is_public, ztc.created_at,
       ztc.zendesk_created_at, zt.subject as ticket_subject, zt.status as ticket_status,
       zt.priority as ticket_priority, zt.tags as ticket_tags,
       zt.company_id
FROM zendesk_ticket_comments ztc
JOIN zendesk_tickets zt ON ztc.ticket_id = zt.id
WHERE zt.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR zt.company_id = $1)
  AND ($2::timestamptz IS NULL OR ztc.zendesk_created_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
  )
ORDER BY ztc.zendesk_created_at DESC
LIMIT $3 OFFSET $4;

-- name: ListGongCallsForBackfill :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
-- Only returns records that don't already have an interaction
SELECT id, gong_call_id, title, started_at, duration_seconds, direction, scope,
       media, language, url, brief, highlights, outline, action_items,
       primary_user_id, primary_user_email, primary_user_name, parties,
       company_id, raw, synced_at, created_at, updated_at, transcript,
       ai_summary, ai_summary_generated_at
FROM gong_calls
WHERE company_id IS NOT NULL
  AND ($1::uuid IS NULL OR company_id = $1)
  AND ($2::timestamptz IS NULL OR started_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'gong_call' AND i.source_record_id = gong_calls.id
  )
ORDER BY started_at DESC
LIMIT $3 OFFSET $4;

-- name: ListCalendarEventsForBackfill :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
-- Only returns records that don't already have an interaction
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE company_id IS NOT NULL
  AND status != 'cancelled'
  AND ($1::uuid IS NULL OR company_id = $1)
  AND ($2::timestamptz IS NULL OR start_time >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'calendar_event' AND i.source_record_id = google_calendar_events.id
  )
ORDER BY start_time DESC
LIMIT $3 OFFSET $4;

-- name: CountActivityLogsForBackfill :one
-- Only counts records that don't already have an interaction
SELECT COUNT(*)
FROM activity_logs al
WHERE al.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR al.company_id = $1)
  AND ($2::timestamptz IS NULL OR al.activity_date >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'activity_log' AND i.source_record_id = al.id
  );

-- name: CountGmailEmailsForBackfill :one
-- Only counts records that don't already have an interaction
SELECT COUNT(*)
FROM gmail_emails ge
WHERE ge.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR ge.company_id = $1)
  AND ($2::timestamptz IS NULL OR ge.received_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'gmail_email' AND i.source_record_id = ge.id
  );

-- name: CountZendeskCommentsForBackfill :one
-- Only counts records that don't already have an interaction
SELECT COUNT(*)
FROM zendesk_ticket_comments ztc
JOIN zendesk_tickets zt ON ztc.ticket_id = zt.id
WHERE zt.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR zt.company_id = $1)
  AND ($2::timestamptz IS NULL OR ztc.zendesk_created_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
  );

-- name: ListZendeskTicketsForBackfill :many
-- Lists zendesk tickets for backfill into interactions table
SELECT t.id, t.ticket_id, t.subject, t.description, t.status, t.priority,
       t.requester_email, t.requester_name, t.assignee_name,
       t.organization_id, t.organization_name, t.company_id,
       t.zendesk_created_at, t.zendesk_updated_at, t.url, t.tags
FROM zendesk_tickets t
WHERE t.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR t.company_id = $1)
  AND ($2::timestamptz IS NULL OR t.zendesk_created_at >= $2)
ORDER BY t.zendesk_created_at
LIMIT $3 OFFSET $4;

-- name: CountZendeskTicketsForBackfill :one
SELECT COUNT(*)
FROM zendesk_tickets
WHERE company_id IS NOT NULL
  AND ($1::uuid IS NULL OR company_id = $1)
  AND ($2::timestamptz IS NULL OR zendesk_created_at >= $2);

-- name: CountGongCallsForBackfill :one
-- Only counts records that don't already have an interaction
SELECT COUNT(*)
FROM gong_calls gc
WHERE gc.company_id IS NOT NULL
  AND ($1::uuid IS NULL OR gc.company_id = $1)
  AND ($2::timestamptz IS NULL OR gc.started_at >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'gong_call' AND i.source_record_id = gc.id
  );

-- name: CountCalendarEventsForBackfill :one
-- Only counts records that don't already have an interaction
SELECT COUNT(*)
FROM google_calendar_events gce
WHERE gce.company_id IS NOT NULL
  AND gce.status != 'cancelled'
  AND ($1::uuid IS NULL OR gce.company_id = $1)
  AND ($2::timestamptz IS NULL OR gce.start_time >= $2)
  AND NOT EXISTS (
      SELECT 1 FROM interactions i
      WHERE i.source_type = 'calendar_event' AND i.source_record_id = gce.id
  );

-- ============================================================================
-- Semantic Search queries (Hybrid FTS + Vector with RRF)
-- ============================================================================

-- name: HybridSearchChunks :many
-- Hybrid search combining FTS keyword search with vector similarity search
-- Uses Reciprocal Rank Fusion (RRF) to merge results from both methods
-- Parameters:
--   $1: query text (for FTS - uses websearch_to_tsquery)
--   $2: query embedding (vector for semantic similarity)
--   $3: company_id filter (NULL for all companies)
--   $4: source_types filter (NULL or empty array for all types)
--   $5: since filter (NULL for all time)
--   $6: limit (max results to return)
WITH kw AS (
    -- Keyword search using full-text search
    SELECT
        ic.id AS chunk_id,
        ROW_NUMBER() OVER (ORDER BY ts_rank(ic.search_vector, websearch_to_tsquery('english', $1)) DESC) AS r
    FROM interaction_chunks ic
    WHERE ic.embedding IS NOT NULL
      AND ic.search_vector @@ websearch_to_tsquery('english', $1)
      AND ($3::uuid IS NULL OR ic.company_id = $3)
      AND ($4::text[] IS NULL OR array_length($4::text[], 1) IS NULL OR ic.source_type = ANY($4))
      AND ($5::timestamptz IS NULL OR ic.occurred_at >= $5)
    ORDER BY ts_rank(ic.search_vector, websearch_to_tsquery('english', $1)) DESC
    LIMIT 50
),
vec AS (
    -- Semantic search using vector similarity (cosine distance)
    SELECT
        ic.id AS chunk_id,
        ROW_NUMBER() OVER (ORDER BY ic.embedding <=> $2 ASC) AS r
    FROM interaction_chunks ic
    WHERE ic.embedding IS NOT NULL
      AND ($3::uuid IS NULL OR ic.company_id = $3)
      AND ($4::text[] IS NULL OR array_length($4::text[], 1) IS NULL OR ic.source_type = ANY($4))
      AND ($5::timestamptz IS NULL OR ic.occurred_at >= $5)
    ORDER BY ic.embedding <=> $2 ASC
    LIMIT 50
),
fused AS (
    -- Reciprocal Rank Fusion: combine ranks from both methods
    -- RRF formula: 1/(k + rank) where k=60 is a constant that prevents high-ranked items from dominating
    SELECT
        COALESCE(kw.chunk_id, vec.chunk_id) AS chunk_id,
        (COALESCE(1.0 / (60 + kw.r), 0.0) + COALESCE(1.0 / (60 + vec.r), 0.0))::real AS rrf_score
    FROM kw
    FULL OUTER JOIN vec ON kw.chunk_id = vec.chunk_id
    ORDER BY rrf_score DESC
    LIMIT $6
)
SELECT
    ic.id,
    ic.interaction_id,
    ic.company_id,
    c.name AS company_name,
    ic.source_type,
    i.source_record_id,
    i.conversation_key,
    ic.occurred_at,
    ic.chunk_index,
    ic.chunk_kind,
    ic.start_ms,
    ic.end_ms,
    ic.speaker,
    ic.title,
    ic.content,
    f.rrf_score::real AS score
FROM fused f
JOIN interaction_chunks ic ON f.chunk_id = ic.id
JOIN interactions i ON ic.interaction_id = i.id
JOIN companies c ON ic.company_id = c.id
ORDER BY f.rrf_score DESC;

-- name: VectorSearchChunks :many
-- Pure vector similarity search (semantic search without keyword matching)
SELECT
    ic.id,
    ic.interaction_id,
    ic.company_id,
    c.name AS company_name,
    ic.source_type,
    i.source_record_id,
    ic.occurred_at,
    ic.chunk_index,
    ic.chunk_kind,
    ic.start_ms,
    ic.end_ms,
    ic.speaker,
    ic.title,
    ic.content,
    (1 - (ic.embedding <=> $1))::real AS score  -- Convert distance to similarity (0-1)
FROM interaction_chunks ic
JOIN interactions i ON ic.interaction_id = i.id
JOIN companies c ON ic.company_id = c.id
WHERE ic.embedding IS NOT NULL
  AND ($2::uuid IS NULL OR ic.company_id = $2)
  AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
  AND ($4::timestamptz IS NULL OR ic.occurred_at >= $4)
ORDER BY ic.embedding <=> $1 ASC
LIMIT $5;

-- ============================================================================
-- Sentiment Analysis queries
-- ============================================================================
--
-- INTERACTION-LEVEL LABEL THRESHOLDS (used in neg_rate, pos_rate calculations):
--   negative: sentiment <= -0.2
--   neutral:  sentiment > -0.2 AND sentiment < 0.2
--   positive: sentiment >= 0.2
--
-- SOURCE TYPE WEIGHTS (for weighted aggregation):
--   Account Sentiment (excludes zendesk): gong_call: 2.0, gmail_email: 1.0, activity_log: 1.0, calendar_event: 0.5
--   Support Sentiment (zendesk only): zendesk_comment: 1.0
--
-- These thresholds must stay in sync with:
--   - internal/ai/sentiment_worker.go (SentimentLabelNegativeThreshold, etc.)
--   - internal/api/sentiment_reporting_handlers.go (InteractionLabelNegativeThreshold, etc.)
--   - db/queries/sentiment_reporting.sql (header documentation)
-- ============================================================================

-- name: ClaimSentimentJobs :many
-- Lease-based job claiming with FOR UPDATE SKIP LOCKED to prevent double-processing
-- Returns jobs that are either queued or have expired locks
WITH claimed AS (
    SELECT icj.id
    FROM interaction_chunk_jobs icj
    WHERE icj.job_type = 'sentiment'
      AND (
          (icj.status = 'queued' AND icj.locked_at IS NULL)
          OR (icj.status = 'processing' AND icj.lock_expires_at < NOW())
      )
      AND icj.attempts < $1  -- max_attempts
    ORDER BY icj.created_at ASC
    LIMIT $2  -- batch_size
    FOR UPDATE SKIP LOCKED
)
UPDATE interaction_chunk_jobs icj
SET status = 'processing',
    locked_at = NOW(),
    locked_by = $3,  -- worker_id
    lock_expires_at = NOW() + INTERVAL '5 minutes',
    updated_at = NOW()
FROM claimed
WHERE icj.id = claimed.id
RETURNING icj.id, icj.chunk_id, icj.attempts;

-- name: GetChunkContentForSentiment :one
-- Get chunk content and metadata for sentiment processing
-- Includes source_record_id for building thread context (Zendesk)
SELECT ic.id, ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at,
       ic.title, ic.content, ic.chunk_kind, ic.segments,
       ic.sentiment, ic.sentiment_prompt_version, ic.chunk_index,
       i.source_record_id, i.conversation_key
FROM interaction_chunks ic
JOIN interactions i ON ic.interaction_id = i.id
WHERE ic.id = $1;

-- name: UpdateChunkSentiment :exec
-- Update chunk with sentiment results and provenance
-- Includes severity scoring and affect strength (added in v4 schema)
UPDATE interaction_chunks
SET sentiment = $2,
    sentiment_label = $3,
    sentiment_quote = $4,
    sentiment_quote_start = $5,
    sentiment_quote_end = $6,
    sentiment_computed_at = NOW(),
    sentiment_model = $7,
    sentiment_model_version = $8,
    sentiment_prompt_version = $9,
    sentiment_language = $10,
    sentiment_confidence = $11,
    sentiment_evidence = $12,
    external_sentiment = $13,
    external_sentiment_label = $14,
    external_sentiment_quote = $15,
    external_sentiment_quote_start = $16,
    external_sentiment_quote_end = $17,
    external_sentiment_confidence = $18,
    external_sentiment_evidence = $19,
    schema_version = $20,
    -- Severity scoring (independent of sentiment)
    severity_score = $21,
    severity_label = $22,
    severity_confidence = $23,
    severity_evidence = $24,
    -- Affect strength (emotional intensity)
    affect_strength = $25,
    affect_label = $26,
    -- Thread context metadata
    thread_context_meta = $27,
    -- Churn risk detection (v5)
    churn_risk_score = $28,
    churn_risk_label = $29,
    churn_risk_confidence = $30,
    churn_signals = $31,
    competitors_mentioned = $32,
    churn_evidence_quote = $33,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkSentimentJobComplete :exec
-- Mark job as completed and release lock
UPDATE interaction_chunk_jobs
SET status = 'completed',
    attempts = attempts + 1,
    last_error = NULL,
    locked_at = NULL,
    locked_by = NULL,
    lock_expires_at = NULL,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkSentimentJobFailed :exec
-- Mark job as failed (will retry if under max_attempts)
UPDATE interaction_chunk_jobs
SET status = CASE WHEN attempts + 1 >= $3 THEN 'failed' ELSE 'queued' END,
    attempts = attempts + 1,
    last_error = $2,
    locked_at = NULL,
    locked_by = NULL,
    lock_expires_at = NULL,
    updated_at = NOW()
WHERE id = $1;

-- name: ReleaseExpiredSentimentLocks :exec
-- Reset stale locks so jobs can be retried
UPDATE interaction_chunk_jobs
SET status = 'queued',
    locked_at = NULL,
    locked_by = NULL,
    lock_expires_at = NULL,
    updated_at = NOW()
WHERE job_type = 'sentiment'
  AND status = 'processing'
  AND lock_expires_at < NOW();

-- name: ListChunksForSentimentBackfill :many
-- Find chunks needing sentiment analysis for backfill
SELECT ic.id
FROM interaction_chunks ic
LEFT JOIN interaction_chunk_jobs icj ON ic.id = icj.chunk_id AND icj.job_type = 'sentiment'
WHERE ($1::uuid IS NULL OR ic.company_id = $1)
  AND ($2::timestamptz IS NULL OR ic.occurred_at >= $2)
  AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
  AND (
      ic.sentiment IS NULL
      OR ic.sentiment_prompt_version IS NULL
      OR ic.sentiment_prompt_version != $4  -- current_prompt_version
  )
  AND (icj.id IS NULL OR icj.status = 'failed')
ORDER BY ic.occurred_at DESC
LIMIT $5 OFFSET $6;

-- name: CountChunksForSentimentBackfill :one
-- Count chunks needing sentiment analysis
SELECT COUNT(*)
FROM interaction_chunks ic
LEFT JOIN interaction_chunk_jobs icj ON ic.id = icj.chunk_id AND icj.job_type = 'sentiment'
WHERE ($1::uuid IS NULL OR ic.company_id = $1)
  AND ($2::timestamptz IS NULL OR ic.occurred_at >= $2)
  AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
  AND (
      ic.sentiment IS NULL
      OR ic.sentiment_prompt_version IS NULL
      OR ic.sentiment_prompt_version != $4
  )
  AND (icj.id IS NULL OR icj.status = 'failed');

-- name: ListChunksNeedingSeverityBackfill :many
-- Find non-zendesk chunks that have sentiment but are missing severity/affect
-- These need to be re-processed with the v4 prompt to get severity/affect data
SELECT ic.id
FROM interaction_chunks ic
LEFT JOIN interaction_chunk_jobs icj ON ic.id = icj.chunk_id AND icj.job_type = 'sentiment'
WHERE ic.sentiment IS NOT NULL
  AND ic.severity_score IS NULL
  AND ic.source_type != 'zendesk_comment'
  AND ($1::uuid IS NULL OR ic.company_id = $1)
  AND (icj.id IS NULL OR icj.status != 'queued')
ORDER BY ic.occurred_at DESC
LIMIT $2 OFFSET $3;

-- name: CountChunksNeedingSeverityBackfill :one
-- Count non-zendesk chunks needing severity/affect backfill
SELECT COUNT(*)
FROM interaction_chunks ic
LEFT JOIN interaction_chunk_jobs icj ON ic.id = icj.chunk_id AND icj.job_type = 'sentiment'
WHERE ic.sentiment IS NOT NULL
  AND ic.severity_score IS NULL
  AND ic.source_type != 'zendesk_comment'
  AND ($1::uuid IS NULL OR ic.company_id = $1)
  AND (icj.id IS NULL OR icj.status != 'queued');

-- name: GetSentimentTimeSeries :many
-- Aggregate sentiment by time bucket using median rollup at interaction level
-- Returns both Account Sentiment (non-zendesk) and Support Sentiment (zendesk only)
-- Source weights: gong_call=2.0, gmail_email=1.0, activity_log=1.0, calendar_event=0.5, zendesk_comment=1.0
-- Recency weight: exp(-0.02 * days_ago)
WITH account_source_weights AS (
    -- Account sentiment sources (excludes zendesk)
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
support_source_weights AS (
    -- Support sentiment sources (zendesk only)
    SELECT 'zendesk_comment'::text as source_type, 1.0::real as weight
),
interaction_medians AS (
    SELECT
        ic.interaction_id,
        i.occurred_at,
        ic.source_type,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - i.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = $1
      AND ic.sentiment IS NOT NULL
      AND i.occurred_at >= NOW() - ($2 || ' days')::interval
      AND i.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
    GROUP BY ic.interaction_id, i.occurred_at, ic.source_type
)
SELECT
    DATE_TRUNC($4, im.occurred_at)::date AS bucket,
    -- Account sentiment (excludes zendesk) - COALESCE to 0 when no account interactions
    COALESCE(SUM(im.median_sentiment * COALESCE(asw.weight, 0) * im.recency_weight) /
     NULLIF(SUM(COALESCE(asw.weight, 0) * im.recency_weight), 0), 0)::real AS avg_account_sentiment,
    -- Support sentiment (zendesk only) - COALESCE to 0 when no support interactions
    COALESCE(SUM(im.median_sentiment * COALESCE(ssw.weight, 0) * im.recency_weight) /
     NULLIF(SUM(COALESCE(ssw.weight, 0) * im.recency_weight), 0), 0)::real AS avg_support_sentiment,
    COALESCE(COUNT(*) FILTER (WHERE im.median_sentiment <= -0.2)::float / NULLIF(COUNT(*), 0), 0)::real AS neg_rate,
    COALESCE(COUNT(*) FILTER (WHERE im.median_sentiment >= 0.2)::float / NULLIF(COUNT(*), 0), 0)::real AS pos_rate,
    COALESCE(COUNT(*) FILTER (WHERE im.median_sentiment > -0.2 AND im.median_sentiment < 0.2)::float / NULLIF(COUNT(*), 0), 0)::real AS neu_rate,
    COALESCE(STDDEV(im.median_sentiment), 0)::real AS volatility,
    COALESCE(MIN(im.median_sentiment), 0)::real AS min_sentiment,
    COUNT(*) FILTER (WHERE im.source_type != 'zendesk_comment')::int AS account_interaction_count,
    COUNT(*) FILTER (WHERE im.source_type = 'zendesk_comment')::int AS support_interaction_count
FROM interaction_medians im
LEFT JOIN account_source_weights asw ON im.source_type = asw.source_type
LEFT JOIN support_source_weights ssw ON im.source_type = ssw.source_type
GROUP BY bucket
ORDER BY bucket;

-- name: GetTopNegativeInteractions :many
-- Get top negative interactions for drivers with representative quotes
-- Enhanced to return ticket subject and comment content for Zendesk interactions
-- Optional contact_email filter ($5) to show only interactions from a specific external contact
-- Optional severity_labels filter ($6) to show only interactions with matching severity
-- Optional affect_labels filter ($7) to show only interactions with matching affect
WITH negative_interactions_base AS (
    SELECT
        ic.interaction_id,
        ic.source_type,
        i.source_record_id,
        i.metadata,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Get max severity/affect per interaction for filtering
        MAX(ic.severity_label) as max_severity_label,
        MAX(ic.affect_label) as max_affect_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = $1
      AND ic.sentiment IS NOT NULL
      AND i.occurred_at >= NOW() - ($2 || ' days')::interval
      AND i.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
    GROUP BY ic.interaction_id, ic.source_type, i.source_record_id, i.metadata
),
interaction_scores AS (
    SELECT
        nib.interaction_id,
        nib.median_sentiment
    FROM negative_interactions_base nib
    -- Optional: filter by contact email if provided
    LEFT JOIN zendesk_ticket_comments ztc
        ON nib.source_type = 'zendesk_comment' AND nib.source_record_id = ztc.id
    WHERE (($5::text IS NULL OR $5::text = '') OR (
        -- Match contact email based on source type
        CASE
            WHEN nib.source_type = 'zendesk_comment' AND ztc.author_role = 'end-user'
                THEN nib.metadata->>'author_email' = $5
            WHEN nib.source_type = 'gmail_email'
                THEN nib.metadata->>'from_address' = $5
            ELSE FALSE
        END
    ))
      -- Optional: filter by severity labels (AND logic with affect filter)
      AND ($6::text[] IS NULL OR array_length($6::text[], 1) IS NULL OR nib.max_severity_label = ANY($6))
      -- Optional: filter by affect labels (AND logic with severity filter)
      AND ($7::text[] IS NULL OR array_length($7::text[], 1) IS NULL OR nib.max_affect_label = ANY($7))
    ORDER BY nib.median_sentiment ASC
    LIMIT $4
),
representative_chunks AS (
    SELECT DISTINCT ON (ic.interaction_id)
        ic.interaction_id,
        ic.id as chunk_id,
        ic.sentiment,
        ic.sentiment_quote,
        ic.sentiment_quote_start,
        ic.sentiment_quote_end,
        ic.start_ms,
        ic.end_ms,
        ic.content as chunk_content,
        -- V4 fields
        ic.severity_score,
        ic.severity_label,
        ic.affect_strength,
        ic.affect_label,
        -- V4 evidence (first item for display)
        ic.sentiment_evidence
    FROM interaction_chunks ic
    JOIN interaction_scores isc ON ic.interaction_id = isc.interaction_id
    WHERE ic.sentiment IS NOT NULL
    ORDER BY ic.interaction_id,
             (ic.sentiment_quote_start IS NOT NULL) DESC,
             LENGTH(COALESCE(ic.content, '')) DESC,
             ic.sentiment ASC
)
SELECT
    i.id as interaction_id,
    i.occurred_at,
    i.source_type,
    i.source_record_id,
    i.metadata,
    isc.median_sentiment::real as interaction_score,
    rc.chunk_id,
    -- Use sentiment_quote if available, otherwise extract from evidence or chunk content
    COALESCE(rc.sentiment_quote, LEFT(rc.chunk_content, 200)) as quote,
    rc.sentiment_quote_start as quote_start,
    rc.sentiment_quote_end as quote_end,
    rc.start_ms,
    rc.end_ms,
    -- V4 fields
    rc.severity_score,
    rc.severity_label,
    rc.affect_strength,
    rc.affect_label,
    -- Zendesk-specific context: ticket subject and comment snippet
    zt.subject as ticket_subject,
    COALESCE(LEFT(ztc.body, 300), '')::text as comment_snippet,
    zt.ticket_id as zendesk_ticket_id
FROM interaction_scores isc
JOIN interactions i ON isc.interaction_id = i.id
JOIN representative_chunks rc ON isc.interaction_id = rc.interaction_id
-- Left join Zendesk data for enrichment
LEFT JOIN zendesk_ticket_comments ztc ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
LEFT JOIN zendesk_tickets zt ON ztc.ticket_id = zt.id
ORDER BY isc.median_sentiment ASC;

-- name: GetSentimentCoverageStats :one
-- Get sentiment coverage statistics for a company
SELECT 
    COUNT(DISTINCT i.id)::int as total_interactions,
    COUNT(DISTINCT CASE WHEN ic.sentiment IS NOT NULL THEN i.id END)::int as with_sentiment,
    COUNT(DISTINCT CASE WHEN ic.sentiment IS NULL THEN i.id END)::int as missing_sentiment,
    ARRAY_AGG(DISTINCT ic.source_type) FILTER (WHERE ic.source_type IS NOT NULL) as sources_present
FROM interactions i
LEFT JOIN interaction_chunks ic ON i.id = ic.interaction_id
WHERE i.company_id = $1
  AND i.occurred_at >= NOW() - ($2 || ' days')::interval
  AND i.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
  AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR i.source_type = ANY($3));

-- name: GetAccountSentimentSummary :one
-- Get account-level aggregated sentiment metrics for dashboard display
-- Includes max severity/affect, worst moment, negative count, and distribution
WITH interaction_metrics AS (
    SELECT
        ic.interaction_id,
        i.occurred_at,
        ic.source_type,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        MAX(ic.severity_score) as max_severity_score,
        MAX(ic.severity_label) as max_severity_label,
        MAX(ic.affect_strength) as max_affect_strength,
        MAX(ic.affect_label) as max_affect_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = $1
      AND ic.sentiment IS NOT NULL
      AND i.occurred_at >= NOW() - ($2 || ' days')::interval
      AND i.occurred_at <= NOW()
      AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
    GROUP BY ic.interaction_id, i.occurred_at, ic.source_type
)
SELECT
    -- Max severity across all interactions
    COALESCE(MAX(max_severity_score), 0)::real as max_severity_score,
    COALESCE((SELECT max_severity_label FROM interaction_metrics
              WHERE max_severity_score = (SELECT MAX(max_severity_score) FROM interaction_metrics)
              LIMIT 1), 'low') as max_severity_label,
    -- Max affect across all interactions
    COALESCE(MAX(max_affect_strength), 0)::real as max_affect_strength,
    COALESCE((SELECT max_affect_label FROM interaction_metrics
              WHERE max_affect_strength = (SELECT MAX(max_affect_strength) FROM interaction_metrics)
              LIMIT 1), 'calm') as max_affect_label,
    -- Worst sentiment moment
    COALESCE(MIN(median_sentiment), 0)::real as sentiment_min,
    -- 10th percentile sentiment
    COALESCE(PERCENTILE_CONT(0.1) WITHIN GROUP (ORDER BY median_sentiment), 0)::real as sentiment_p10,
    -- Negative interaction count
    COUNT(*) FILTER (WHERE median_sentiment < -0.2)::int as negative_interaction_count,
    -- Total interaction count
    COUNT(*)::int as total_interaction_count,
    -- High impact flag (severity >= 0.5 AND affect >= 0.5)
    (COALESCE(MAX(max_severity_score), 0) >= 0.5 AND COALESCE(MAX(max_affect_strength), 0) >= 0.5) as is_high_impact,
    -- Severity distribution
    COUNT(*) FILTER (WHERE max_severity_score >= 0.75)::int as severity_critical_count,
    COUNT(*) FILTER (WHERE max_severity_score >= 0.5 AND max_severity_score < 0.75)::int as severity_high_count,
    COUNT(*) FILTER (WHERE max_severity_score >= 0.25 AND max_severity_score < 0.5)::int as severity_moderate_count,
    COUNT(*) FILTER (WHERE max_severity_score < 0.25 OR max_severity_score IS NULL)::int as severity_low_count,
    -- Affect distribution
    COUNT(*) FILTER (WHERE max_affect_strength >= 0.66)::int as affect_intense_count,
    COUNT(*) FILTER (WHERE max_affect_strength >= 0.33 AND max_affect_strength < 0.66)::int as affect_moderate_count,
    COUNT(*) FILTER (WHERE max_affect_strength < 0.33 OR max_affect_strength IS NULL)::int as affect_calm_count
FROM interaction_metrics;

-- name: CountSentimentJobsByStatus :one
-- Count sentiment jobs by status
SELECT COUNT(*) FROM interaction_chunk_jobs
WHERE job_type = 'sentiment' AND status = $1;

-- name: DeletePendingSentimentJobs :exec
-- Delete pending (queued) sentiment jobs
DELETE FROM interaction_chunk_jobs
WHERE job_type = 'sentiment' AND status = 'queued'
AND ($1::uuid IS NULL OR chunk_id IN (
    SELECT id FROM interaction_chunks WHERE company_id = $1
));

-- name: AggregateInteractionSentiment :one
-- Aggregate chunk-level sentiment to interaction level
WITH summary AS (
    -- Handle both 'summary' and 'full' chunk kinds (full = small interactions that weren't chunked)
    SELECT DISTINCT ON (ic.interaction_id)
        ic.interaction_id,
        ic.sentiment AS summary_sentiment,
        ic.external_sentiment AS summary_external,
        ic.sentiment_confidence AS summary_confidence
    FROM interaction_chunks ic
    WHERE ic.interaction_id = $1
      AND ic.chunk_kind IN ('summary', 'full')
      AND ic.sentiment IS NOT NULL
      AND (ic.schema_version IN ('sentiment_v3', 'sentiment_v4', 'sentiment_v5') OR ic.schema_version = '' OR ic.schema_version IS NULL)
    ORDER BY ic.interaction_id, ic.updated_at DESC
),
transcript AS (
    -- Handle speaker_turn (calls) and paragraph (emails/documents) chunk kinds
    SELECT
        ic.interaction_id,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) AS transcript_median,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.external_sentiment)
            FILTER (WHERE ic.external_sentiment IS NOT NULL) AS transcript_external_median,
        PERCENTILE_CONT(0.1) WITHIN GROUP (ORDER BY ic.external_sentiment)
            FILTER (WHERE ic.external_sentiment IS NOT NULL) AS transcript_external_p10,
        MIN(ic.external_sentiment)
            FILTER (WHERE ic.external_sentiment IS NOT NULL) AS transcript_external_min,
        SUM(ic.external_token_count) AS external_tokens,
        SUM(ic.total_token_count) AS total_tokens,
        COUNT(*) FILTER (WHERE ic.external_sentiment IS NOT NULL) AS external_chunk_count
    FROM interaction_chunks ic
    WHERE ic.interaction_id = $1
      AND ic.chunk_kind IN ('speaker_turn', 'paragraph')
      AND ic.sentiment IS NOT NULL
      AND (ic.schema_version IN ('sentiment_v3', 'sentiment_v4', 'sentiment_v5') OR ic.schema_version = '' OR ic.schema_version IS NULL)
    GROUP BY ic.interaction_id
),
with_coverage AS (
    SELECT
        COALESCE(t.interaction_id, s.interaction_id) AS interaction_id,
        t.transcript_median,
        t.transcript_external_median,
        t.transcript_external_p10,
        t.transcript_external_min,
        COALESCE(t.external_tokens, 0) AS external_tokens,
        COALESCE(t.total_tokens, 0) AS total_tokens,
        COALESCE(t.external_chunk_count, 0) AS external_chunk_count,
        s.summary_sentiment,
        s.summary_external,
        s.summary_confidence,
        CASE WHEN COALESCE(t.total_tokens, 0) > 0
            THEN COALESCE(t.external_tokens, 0)::real / t.total_tokens
            ELSE NULL
        END AS external_coverage,
        (COALESCE(t.external_chunk_count, 0) >= 2
         AND COALESCE(t.external_tokens::real / NULLIF(t.total_tokens, 0), 0) >= 0.2
        ) AS has_sufficient_external_signal
    FROM summary s
    FULL OUTER JOIN transcript t ON s.interaction_id = t.interaction_id
)
SELECT
    COALESCE(CASE
        WHEN summary_sentiment IS NOT NULL AND summary_confidence >= 0.5
            THEN summary_sentiment
        WHEN transcript_median IS NOT NULL
            THEN transcript_median
        ELSE NULL
    END, 0)::real AS sentiment,
    CASE
        WHEN summary_sentiment IS NOT NULL AND summary_confidence >= 0.5 THEN 'summary'
        WHEN transcript_median IS NOT NULL THEN 'transcript'
        ELSE 'none'
    END AS sentiment_source,
    CASE
        WHEN summary_sentiment IS NOT NULL AND summary_confidence >= 0.5 THEN 'high'
        WHEN transcript_median IS NOT NULL THEN 'medium'
        ELSE 'low'
    END AS sentiment_confidence,
    COALESCE(CASE
        WHEN transcript_external_median IS NOT NULL AND has_sufficient_external_signal
            THEN transcript_external_median
        ELSE summary_external
    END, 0)::real AS external_sentiment,
    CASE
        WHEN transcript_external_median IS NOT NULL AND has_sufficient_external_signal
            THEN 'transcript'
        WHEN summary_external IS NOT NULL THEN 'summary'
        ELSE 'none'
    END AS external_sentiment_source,
    COALESCE(external_coverage, 0)::real AS external_coverage,
    COALESCE(CASE WHEN has_sufficient_external_signal THEN transcript_external_p10 ELSE NULL END, 0)::real
        AS external_sentiment_p10,
    COALESCE(CASE WHEN has_sufficient_external_signal THEN transcript_external_min ELSE NULL END, 0)::real
        AS external_sentiment_min,
    CASE
        WHEN summary_sentiment IS NOT NULL
            AND transcript_external_median IS NOT NULL
            AND has_sufficient_external_signal
        THEN (
            (summary_sentiment >= 0.2 AND transcript_external_median <= -0.2)
            OR (ABS(summary_sentiment - transcript_external_median) >= 0.6)
            OR (summary_sentiment >= 0.2 AND transcript_external_p10 <= -0.5)
        )
        ELSE FALSE
    END AS sentiment_disagreement,
    CASE
        WHEN summary_sentiment IS NOT NULL
            AND transcript_external_median IS NOT NULL
            AND has_sufficient_external_signal
        THEN
            CASE
                WHEN summary_sentiment >= 0.2 AND transcript_external_median <= -0.2
                    THEN 'summary_positive_external_negative'
                WHEN ABS(summary_sentiment - transcript_external_median) >= 0.6
                    THEN 'delta_exceeds_threshold'
                WHEN summary_sentiment >= 0.2 AND transcript_external_p10 <= -0.5
                    THEN 'bad_moment_despite_positive_summary'
                ELSE NULL
            END
        ELSE NULL
    END AS sentiment_disagreement_reason
FROM with_coverage;

-- name: UpdateInteractionSentiment :exec
UPDATE interactions
SET sentiment = $2,
    sentiment_source = $3,
    sentiment_confidence = $4,
    external_sentiment = $5,
    external_sentiment_source = $6,
    external_coverage = $7,
    external_sentiment_p10 = $8,
    external_sentiment_min = $9,
    sentiment_disagreement = $10,
    sentiment_disagreement_reason = $11,
    updated_at = NOW()
WHERE id = $1;

-- ============================================================================
-- Interaction Jobs queries (for creating interactions from source records)
-- ============================================================================

-- name: CreateInteractionJob :one
-- Create a job to create an interaction from a source record.
-- Uses ON CONFLICT to handle duplicates - if job exists and is pending/failed, keeps it.
INSERT INTO interaction_jobs (source_type, source_record_id, company_id, status)
VALUES ($1, $2, $3, 'pending')
ON CONFLICT (source_type, source_record_id)
DO UPDATE SET
    updated_at = NOW()
RETURNING *;

-- name: ForceRequeueInteractionJob :one
-- Force an interaction job back to pending so an existing completed/failed job is reprocessed.
INSERT INTO interaction_jobs (source_type, source_record_id, company_id, status)
VALUES ($1, $2, $3, 'pending')
ON CONFLICT (source_type, source_record_id)
DO UPDATE SET
    company_id = EXCLUDED.company_id,
    status = 'pending',
    attempts = 0,
    last_error = NULL,
    completed_at = NULL,
    updated_at = NOW()
RETURNING *;

-- name: CompleteInteractionJob :exec
-- Mark an interaction job as completed (interaction was created successfully)
UPDATE interaction_jobs
SET status = 'completed',
    completed_at = NOW(),
    updated_at = NOW()
WHERE source_type = $1 AND source_record_id = $2;

-- name: FailInteractionJob :exec
-- Mark an interaction job as failed with error message
UPDATE interaction_jobs
SET status = CASE WHEN attempts + 1 >= max_attempts THEN 'failed' ELSE 'pending' END,
    attempts = attempts + 1,
    last_error = $3,
    updated_at = NOW()
WHERE source_type = $1 AND source_record_id = $2;

-- name: GetPendingInteractionJobs :many
-- Get pending interaction jobs for processing, ordered by creation time
SELECT *
FROM interaction_jobs
WHERE status = 'pending'
  AND attempts < max_attempts
  AND ($1::text IS NULL OR source_type = $1)
ORDER BY created_at ASC
LIMIT $2;

-- name: GetFailedInteractionJobs :many
-- Get failed interaction jobs for review/retry
SELECT *
FROM interaction_jobs
WHERE status = 'failed'
  AND ($1::text IS NULL OR source_type = $1)
ORDER BY updated_at DESC
LIMIT $2;

-- name: CountInteractionJobsByStatus :one
-- Count interaction jobs by status
SELECT COUNT(*) FROM interaction_jobs
WHERE status = $1
  AND ($2::text IS NULL OR source_type = $2);

-- name: RetryFailedInteractionJobs :exec
-- Reset failed jobs to pending for retry
UPDATE interaction_jobs
SET status = 'pending',
    attempts = 0,
    last_error = NULL,
    updated_at = NOW()
WHERE status = 'failed'
  AND ($1::text IS NULL OR source_type = $1);

-- name: DeleteCompletedInteractionJobs :exec
-- Clean up old completed jobs (older than specified days)
DELETE FROM interaction_jobs
WHERE status = 'completed'
  AND completed_at < NOW() - ($1 || ' days')::interval;

-- ============================================================================
-- At-Risk Contacts queries
-- ============================================================================

-- name: GetContactsAtRisk :many
-- Aggregate negative interactions by EXTERNAL contacts (customers) for at-risk display
-- Contact info extracted from metadata JSONB based on source type
-- Filters: Zendesk = end-user role only, Gmail = excludes @solo.io (internal)
-- Returns top N contacts with most negative interactions
WITH negative_interactions AS (
    SELECT
        i.id as interaction_id,
        i.source_type,
        i.occurred_at,
        -- Extract contact email based on source type (external contacts only)
        CASE
            WHEN i.source_type = 'zendesk_comment' AND ztc.author_role = 'end-user'
                THEN i.metadata->>'author_email'
            WHEN i.source_type = 'gmail_email' AND NOT (i.metadata->>'from_address' ILIKE '%@solo.io%')
                THEN i.metadata->>'from_address'
            ELSE NULL
        END as contact_email,
        -- Extract contact name based on source type
        CASE
            WHEN i.source_type = 'zendesk_comment' AND ztc.author_role = 'end-user'
                THEN i.metadata->>'author_name'
            WHEN i.source_type = 'gmail_email' AND NOT (i.metadata->>'from_address' ILIKE '%@solo.io%')
                THEN i.metadata->>'from_address'
            ELSE NULL
        END as contact_name,
        isc.median_sentiment
    FROM interactions i
    JOIN (
        SELECT
            ic.interaction_id,
            PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment
        FROM interaction_chunks ic
        WHERE ic.company_id = $1
          AND ic.sentiment IS NOT NULL
          AND ic.occurred_at >= NOW() - ($2 || ' days')::interval
          AND ic.occurred_at <= NOW()
          AND ($3::text[] IS NULL OR array_length($3::text[], 1) IS NULL OR ic.source_type = ANY($3))
        GROUP BY ic.interaction_id
        -- Use -0.3 threshold (stricter than standard -0.2) to surface only clearly at-risk contacts
        HAVING PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) < -0.3
    ) isc ON i.id = isc.interaction_id
    -- Left join to get author_role for Zendesk comments
    LEFT JOIN zendesk_ticket_comments ztc
        ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
    WHERE i.company_id = $1
),
contact_aggregates AS (
    SELECT
        contact_email,
        MAX(contact_name) as contact_name,
        COUNT(*) as negative_count,
        MAX(occurred_at) as last_negative_at,
        ARRAY_AGG(DISTINCT source_type) as sources,
        ARRAY_AGG(interaction_id::text) as interaction_ids
    FROM negative_interactions
    WHERE contact_email IS NOT NULL
      AND contact_email != ''
    GROUP BY contact_email
)
SELECT
    contact_email,
    contact_name,
    negative_count::int,
    last_negative_at,
    sources,
    interaction_ids
FROM contact_aggregates
ORDER BY negative_count DESC, last_negative_at DESC
LIMIT $4;

-- ============================================================================
-- Portfolio-Level Negative Interactions
-- ============================================================================

-- name: GetPortfolioNegativeInteractions :many
-- Get top negative interactions across ALL companies for sentiment reporting page
-- Filters: sentiment <= -0.4, severity >= 0.5, affect >= 0.5, configurable time window
-- Optional source_types filter
-- Returns same structure as GetTopNegativeInteractions but with company info
WITH negative_interactions_base AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        i.source_record_id,
        i.metadata,
        c.name AS company_name,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        MAX(ic.severity_score) as max_severity_score,
        MAX(ic.severity_label) as max_severity_label,
        MAX(ic.affect_strength) as max_affect_strength,
        MAX(ic.affect_label) as max_affect_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    JOIN companies c ON ic.company_id = c.id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND i.occurred_at >= NOW() - $1::interval
      AND i.occurred_at <= NOW()
      AND i.sentiment_false_positive = FALSE  -- Exclude false positives
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, i.source_record_id, i.metadata, c.name
    -- Filter at the AGGREGATED interaction level (not chunk level)
    HAVING PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) <= -0.4
      AND MAX(ic.severity_score) >= 0.5
      AND MAX(ic.affect_strength) >= 0.5
    ORDER BY median_sentiment ASC
    LIMIT $3
),
representative_chunks AS (
    SELECT DISTINCT ON (ic.interaction_id)
        ic.interaction_id,
        ic.id as chunk_id,
        ic.sentiment,
        ic.sentiment_quote,
        ic.sentiment_quote_start,
        ic.sentiment_quote_end,
        ic.start_ms,
        ic.end_ms,
        ic.content as chunk_content,
        ic.severity_score,
        ic.severity_label,
        ic.affect_strength,
        ic.affect_label,
        ic.sentiment_evidence
    FROM interaction_chunks ic
    JOIN negative_interactions_base nib ON ic.interaction_id = nib.interaction_id
    WHERE ic.sentiment IS NOT NULL
    ORDER BY ic.interaction_id,
             (ic.sentiment_quote_start IS NOT NULL) DESC,
             LENGTH(COALESCE(ic.content, '')) DESC,
             ic.sentiment ASC
)
SELECT
    nib.interaction_id,
    i.occurred_at,
    nib.source_type,
    nib.source_record_id,
    nib.metadata,
    nib.median_sentiment::real as interaction_score,
    rc.chunk_id,
    COALESCE(rc.sentiment_quote, LEFT(rc.chunk_content, 200)) as quote,
    rc.sentiment_quote_start as quote_start,
    rc.sentiment_quote_end as quote_end,
    rc.start_ms,
    rc.end_ms,
    rc.severity_score,
    rc.severity_label,
    rc.affect_strength,
    rc.affect_label,
    nib.company_id,
    nib.company_name,
    -- Zendesk-specific context
    zt.subject as ticket_subject,
    COALESCE(LEFT(ztc.body, 300), '')::text as comment_snippet,
    zt.ticket_id as zendesk_ticket_id
FROM negative_interactions_base nib
JOIN interactions i ON nib.interaction_id = i.id
JOIN representative_chunks rc ON nib.interaction_id = rc.interaction_id
-- Left join Zendesk data for enrichment
LEFT JOIN zendesk_ticket_comments ztc ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
LEFT JOIN zendesk_tickets zt ON ztc.ticket_id = zt.id
ORDER BY nib.median_sentiment ASC;

-- name: GetInteractionMaxSeverityAffect :one
-- Get the max severity_score and affect_strength from interaction_chunks for a given interaction
SELECT
    MAX(ic.severity_score) as max_severity_score,
    MAX(ic.affect_strength) as max_affect_strength,
    (SELECT ic2.severity_label FROM interaction_chunks ic2
     WHERE ic2.interaction_id = $1 AND ic2.severity_score IS NOT NULL
     ORDER BY ic2.severity_score DESC LIMIT 1) as max_severity_label,
    (SELECT ic3.affect_label FROM interaction_chunks ic3
     WHERE ic3.interaction_id = $1 AND ic3.affect_strength IS NOT NULL
     ORDER BY ic3.affect_strength DESC LIMIT 1) as max_affect_label
FROM interaction_chunks ic
WHERE ic.interaction_id = $1;

-- ============================================================================
-- Churn Risk Interactions queries
-- ============================================================================

-- name: GetPortfolioChurnRiskInteractions :many
-- Get top churn risk interactions across ALL companies for sentiment reporting page
-- Filters: churn_risk_score >= min_score, source_types IN ['gong_call', 'gmail_email']
-- Returns churn-specific fields: signals, competitors, evidence quote
WITH churn_risk_interactions_base AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        i.source_record_id,
        i.metadata,
        c.name AS company_name,
        MAX(ic.churn_risk_score) as max_churn_risk_score,
        MAX(ic.churn_risk_label) as max_churn_risk_label,
        MAX(ic.churn_risk_confidence) as max_churn_risk_confidence
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    JOIN companies c ON ic.company_id = c.id
    WHERE ic.churn_risk_score IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.churn_risk_score >= sqlc.arg(min_score)
      AND i.occurred_at >= NOW() - sqlc.arg(time_interval)::interval
      AND i.occurred_at <= NOW()
      AND i.churn_risk_false_positive = FALSE  -- Exclude false positives
      -- Default to gong_call and gmail_email if no source_types specified
      AND ic.source_type = ANY(COALESCE(NULLIF(sqlc.arg(source_types)::text[], '{}'), ARRAY['gong_call', 'gmail_email']))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, i.source_record_id, i.metadata, c.name
    ORDER BY max_churn_risk_score DESC
    LIMIT sqlc.arg(result_limit)
),
representative_chunks AS (
    SELECT DISTINCT ON (ic.interaction_id)
        ic.interaction_id,
        ic.id as chunk_id,
        ic.churn_risk_score,
        ic.churn_risk_label,
        ic.churn_risk_confidence,
        ic.churn_signals,
        ic.competitors_mentioned,
        ic.churn_evidence_quote,
        ic.sentiment_quote,
        ic.start_ms,
        ic.end_ms,
        ic.content as chunk_content
    FROM interaction_chunks ic
    JOIN churn_risk_interactions_base crib ON ic.interaction_id = crib.interaction_id
    WHERE ic.churn_risk_score IS NOT NULL
    ORDER BY ic.interaction_id,
             ic.churn_risk_score DESC,
             LENGTH(COALESCE(ic.churn_evidence_quote, '')) DESC
)
SELECT
    crib.interaction_id,
    i.occurred_at,
    crib.source_type,
    crib.source_record_id,
    crib.metadata,
    crib.max_churn_risk_score::real as churn_risk_score,
    rc.churn_risk_label,
    rc.churn_risk_confidence::real as churn_risk_confidence,
    rc.churn_signals,
    rc.competitors_mentioned,
    COALESCE(rc.churn_evidence_quote, '') as churn_evidence_quote,
    rc.chunk_id,
    COALESCE(rc.churn_evidence_quote, rc.sentiment_quote, LEFT(rc.chunk_content, 200)) as quote,
    rc.start_ms,
    rc.end_ms,
    crib.company_id,
    crib.company_name
FROM churn_risk_interactions_base crib
JOIN interactions i ON crib.interaction_id = i.id
JOIN representative_chunks rc ON crib.interaction_id = rc.interaction_id
ORDER BY crib.max_churn_risk_score DESC;

-- name: SetInteractionChurnFalsePositive :exec
-- Mark an interaction as a false positive for churn risk detection
UPDATE interactions
SET churn_risk_false_positive = sqlc.arg(is_false_positive),
    updated_at = NOW()
WHERE id = sqlc.arg(interaction_id);

-- name: SetInteractionSentimentFalsePositive :exec
-- Mark an interaction as a false positive for negative sentiment detection
UPDATE interactions
SET sentiment_false_positive = sqlc.arg(is_false_positive),
    updated_at = NOW()
WHERE id = sqlc.arg(interaction_id);
