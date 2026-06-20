-- ============================================================================
-- Documentation Tables Migration
-- ============================================================================
-- This migration adds tables for storing documentation articles and their
-- embeddings for semantic search. The content_hash field enables incremental
-- re-embedding (only processing changed docs).
-- ============================================================================

-- doc_articles stores documentation article metadata and content
CREATE TABLE doc_articles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT UNIQUE NOT NULL,
    title TEXT NOT NULL,
    category TEXT NOT NULL,           -- 'onboarding', 'features', 'admin'
    description TEXT,
    content TEXT NOT NULL,            -- Raw markdown
    content_hash BYTEA NOT NULL,      -- For incremental embedding (SHA-256)
    nav_order INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),

    -- Ensure slug is URL-safe (lowercase, alphanumeric, hyphens only)
    CONSTRAINT slug_format CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$')
);

-- Create index on slug for lookups
CREATE INDEX idx_doc_articles_slug ON doc_articles(slug);

-- Create index on category for filtering
CREATE INDEX idx_doc_articles_category ON doc_articles(category);

-- Create index on nav_order for sorting
CREATE INDEX idx_doc_articles_nav_order ON doc_articles(category, nav_order);

-- doc_chunks stores text chunks with embeddings for semantic search
CREATE TABLE doc_chunks (
    id BIGSERIAL PRIMARY KEY,
    doc_article_id UUID NOT NULL REFERENCES doc_articles(id) ON DELETE CASCADE,
    chunk_index INTEGER NOT NULL,
    heading TEXT,                     -- Section heading (e.g., "Getting Started")
    heading_anchor TEXT,              -- URL-safe anchor (e.g., "getting-started")
    content TEXT NOT NULL,            -- Chunk text for search
    embedding vector(1536),           -- Vertex AI embedding (gemini-embedding-001)
    search_vector tsvector,           -- Keyword fallback search
    created_at TIMESTAMPTZ DEFAULT NOW(),

    -- Ensure chunks are unique per article
    UNIQUE (doc_article_id, chunk_index)
);

-- Create HNSW index for vector similarity search (cosine distance)
CREATE INDEX idx_doc_chunks_embedding ON doc_chunks
    USING hnsw (embedding vector_cosine_ops)
    WITH (m = 16, ef_construction = 64);

-- Create GIN index for full-text search fallback
CREATE INDEX idx_doc_chunks_search_vector ON doc_chunks
    USING GIN (search_vector);

-- Create index on doc_article_id for lookups
CREATE INDEX idx_doc_chunks_doc_article_id ON doc_chunks(doc_article_id);

-- Trigger function to update search_vector on insert/update
CREATE FUNCTION doc_chunks_search_vector_trigger() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.heading, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.content, '')), 'B');
    RETURN NEW;
END;
$$;

-- Trigger to automatically update search_vector
CREATE TRIGGER doc_chunks_search_vector_update
    BEFORE INSERT OR UPDATE ON doc_chunks
    FOR EACH ROW
    EXECUTE FUNCTION doc_chunks_search_vector_trigger();

-- Trigger function to update updated_at timestamp
CREATE FUNCTION doc_articles_updated_at_trigger() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$;

-- Trigger to automatically update updated_at
CREATE TRIGGER doc_articles_updated_at
    BEFORE UPDATE ON doc_articles
    FOR EACH ROW
    EXECUTE FUNCTION doc_articles_updated_at_trigger();
