-- ============================================================================
-- Down Migration: Remove Documentation Tables
-- ============================================================================

-- Drop triggers
DROP TRIGGER IF EXISTS doc_articles_updated_at ON doc_articles;
DROP TRIGGER IF EXISTS doc_chunks_search_vector_update ON doc_chunks;

-- Drop trigger functions
DROP FUNCTION IF EXISTS doc_articles_updated_at_trigger();
DROP FUNCTION IF EXISTS doc_chunks_search_vector_trigger();

-- Drop doc_chunks table (cascades to doc_articles via foreign key)
DROP INDEX IF EXISTS idx_doc_chunks_search_vector;
DROP INDEX IF EXISTS idx_doc_chunks_embedding;
DROP INDEX IF EXISTS idx_doc_chunks_doc_article_id;
DROP TABLE IF EXISTS doc_chunks;

-- Drop doc_articles table
DROP INDEX IF EXISTS idx_doc_articles_nav_order;
DROP INDEX IF EXISTS idx_doc_articles_category;
DROP INDEX IF EXISTS idx_doc_articles_slug;
DROP TABLE IF EXISTS doc_articles;
