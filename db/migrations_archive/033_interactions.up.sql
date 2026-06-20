-- Enable pgvector extension for embeddings
CREATE EXTENSION IF NOT EXISTS vector;

-- ============================================================================
-- interactions: unified event log for all customer interactions
-- ============================================================================
CREATE TABLE interactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,

    -- Source tracking (polymorphic reference)
    source_type TEXT NOT NULL,  -- 'activity_log', 'gmail_email', 'zendesk_comment', 'gong_call', 'calendar_event'
    source_record_id UUID NOT NULL,  -- FK to source table (not enforced for flexibility)

    -- Conversation grouping
    conversation_key TEXT,  -- thread_id for gmail, ticket_id for zendesk, etc.

    -- Interaction metadata
    occurred_at TIMESTAMPTZ NOT NULL,
    title TEXT,
    preview TEXT,  -- First ~200 chars of content
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Unique constraint for idempotent upserts
    CONSTRAINT interactions_source_unique UNIQUE (source_type, source_record_id)
);

-- Indexes for querying
CREATE INDEX idx_interactions_company_occurred ON interactions(company_id, occurred_at DESC);
CREATE INDEX idx_interactions_company_source_occurred ON interactions(company_id, source_type, occurred_at DESC);
CREATE INDEX idx_interactions_conversation ON interactions(conversation_key) WHERE conversation_key IS NOT NULL;
CREATE INDEX idx_interactions_metadata ON interactions USING GIN(metadata);

-- Auto-update updated_at
CREATE TRIGGER update_interactions_updated_at
    BEFORE UPDATE ON interactions
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- ============================================================================
-- interaction_chunks: chunk-level retrieval units with FTS + embeddings
-- ============================================================================
CREATE TABLE interaction_chunks (
    id BIGSERIAL PRIMARY KEY,
    interaction_id UUID NOT NULL REFERENCES interactions(id) ON DELETE CASCADE,

    -- Denormalized for efficient filtering
    company_id UUID NOT NULL,
    source_type TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,

    -- Chunk identification
    chunk_index INT NOT NULL,
    chunk_kind TEXT NOT NULL,  -- 'full', 'paragraph', 'speaker_turn', 'window', 'summary'

    -- Transcript offsets (for Gong calls)
    start_ms INT,
    end_ms INT,
    speaker TEXT,

    -- Content
    title TEXT,  -- Repeated from parent for context in search
    content TEXT NOT NULL,
    content_hash BYTEA NOT NULL,  -- SHA-256 of normalized content
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Full-text search
    search_vector TSVECTOR,

    -- Vector embeddings (1536 dimensions for OpenAI text-embedding-ada-002/text-embedding-3-small)
    embedding vector(1536),
    embedding_model TEXT,
    embedded_at TIMESTAMPTZ,

    -- Optional derived fields (for Phase 2+)
    sentiment REAL,
    urgency REAL,
    topics TEXT[],

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Unique constraint for idempotent chunk upserts
    CONSTRAINT interaction_chunks_unique UNIQUE (interaction_id, chunk_index)
);

-- Indexes for querying
CREATE INDEX idx_interaction_chunks_interaction ON interaction_chunks(interaction_id);
CREATE INDEX idx_interaction_chunks_company_occurred ON interaction_chunks(company_id, occurred_at DESC);
CREATE INDEX idx_interaction_chunks_company_source_occurred ON interaction_chunks(company_id, source_type, occurred_at DESC);
CREATE INDEX idx_interaction_chunks_search_vector ON interaction_chunks USING GIN(search_vector);

-- HNSW index for vector similarity search (pgvector 0.5+)
-- Using cosine distance which is most common for text embeddings
CREATE INDEX idx_interaction_chunks_embedding ON interaction_chunks
    USING hnsw(embedding vector_cosine_ops)
    WHERE embedding IS NOT NULL;

-- Auto-update updated_at
CREATE TRIGGER update_interaction_chunks_updated_at
    BEFORE UPDATE ON interaction_chunks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Trigger to maintain search_vector with weighted FTS
-- Weight A: title (highest priority)
-- Weight C: content (lower priority)
CREATE OR REPLACE FUNCTION interaction_chunks_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.content, '')), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER interaction_chunks_search_vector_update
    BEFORE INSERT OR UPDATE OF title, content
    ON interaction_chunks
    FOR EACH ROW
    EXECUTE FUNCTION interaction_chunks_search_vector_trigger();

-- ============================================================================
-- interaction_chunk_jobs: queue for async embedding/enrichment
-- ============================================================================
CREATE TABLE interaction_chunk_jobs (
    id BIGSERIAL PRIMARY KEY,
    chunk_id BIGINT NOT NULL REFERENCES interaction_chunks(id) ON DELETE CASCADE,

    -- Job configuration
    job_type TEXT NOT NULL,  -- 'embed', 'sentiment', 'topics', etc.
    status TEXT NOT NULL DEFAULT 'queued',  -- 'queued', 'processing', 'completed', 'failed'

    -- Retry tracking
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Unique constraint to prevent duplicate jobs
    CONSTRAINT interaction_chunk_jobs_unique UNIQUE (chunk_id, job_type)
);

-- Index for job processing
CREATE INDEX idx_interaction_chunk_jobs_status ON interaction_chunk_jobs(status, created_at);

-- Auto-update updated_at
CREATE TRIGGER update_interaction_chunk_jobs_updated_at
    BEFORE UPDATE ON interaction_chunk_jobs
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
