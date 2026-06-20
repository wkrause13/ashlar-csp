-- ============================================================================
-- Documentation Tables Queries
-- ============================================================================

-- name: GetDocArticleBySlug :one
SELECT * FROM doc_articles WHERE slug = $1;

-- name: GetDocArticleByID :one
SELECT * FROM doc_articles WHERE id = $1;

-- name: ListDocArticles :many
SELECT slug, title, category, description, nav_order FROM doc_articles ORDER BY category, nav_order, title;

-- name: ListDocArticlesByCategory :many
SELECT * FROM doc_articles WHERE category = $1 ORDER BY nav_order, title;

-- name: UpsertDocArticle :one
INSERT INTO doc_articles (slug, title, category, description, content, content_hash, nav_order)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (slug) DO UPDATE SET
    title = EXCLUDED.title,
    description = EXCLUDED.description,
    content = EXCLUDED.content,
    content_hash = EXCLUDED.content_hash,
    nav_order = EXCLUDED.nav_order,
    updated_at = NOW()
RETURNING *;

-- name: DeleteDocChunks :exec
DELETE FROM doc_chunks WHERE doc_article_id = $1;

-- name: InsertDocChunk :one
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
INSERT INTO doc_chunks (doc_article_id, chunk_index, heading, heading_anchor, content, embedding)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, doc_article_id, chunk_index, heading, heading_anchor, content, created_at;

-- name: GetDocChunksByArticleID :many
SELECT * FROM doc_chunks WHERE doc_article_id = $1 ORDER BY chunk_index;

-- name: CountDocChunks :one
SELECT COUNT(*) FROM doc_chunks;

-- name: CountDocArticles :one
SELECT COUNT(*) FROM doc_articles;

-- name: DeleteDocArticle :exec
DELETE FROM doc_articles WHERE slug = $1;

-- name: ListDocArticlesForNav :many
SELECT slug, title, category, description, nav_order FROM doc_articles ORDER BY category, nav_order, title;

-- ============================================================================
-- Semantic Search Queries (Story 2.2)
-- ============================================================================

-- name: SearchDocChunksByEmbedding :many
-- Performs semantic similarity search using pgvector cosine distance
-- Returns top N chunks ranked by similarity (lower distance = more similar)
-- Embeddings are L2-normalized, so <=> operator returns cosine distance
SELECT
    dc.id,
    dc.doc_article_id,
    dc.chunk_index,
    dc.heading,
    dc.heading_anchor,
    dc.content,
    da.slug AS doc_slug,
    da.title AS doc_title,
    (dc.embedding <=> $1::vector) AS distance
FROM doc_chunks dc
JOIN doc_articles da ON dc.doc_article_id = da.id
WHERE dc.embedding IS NOT NULL
ORDER BY dc.embedding <=> $1::vector
LIMIT $2;
