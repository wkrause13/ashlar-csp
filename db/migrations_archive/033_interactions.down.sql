-- Rollback migration 033_interactions

-- Drop tables in reverse order of creation (respecting FK dependencies)
DROP TABLE IF EXISTS interaction_chunk_jobs;
DROP TABLE IF EXISTS interaction_chunks;
DROP TABLE IF EXISTS interactions;

-- Drop trigger function
DROP FUNCTION IF EXISTS interaction_chunks_search_vector_trigger();

-- Note: We don't drop the vector extension as other parts of the system might use it
