-- Add full-text search support for gong_calls table
-- This enables efficient server-side search on call title, brief, and transcript

-- Helper function to extract text from Gong transcript JSONB
-- Gong transcripts are arrays of segments with 'text' fields
CREATE OR REPLACE FUNCTION extract_gong_transcript_text(transcript JSONB)
RETURNS TEXT AS $$
DECLARE
    result TEXT := '';
    segment JSONB;
BEGIN
    IF transcript IS NULL THEN
        RETURN '';
    END IF;

    -- Handle case where transcript is an array of segments
    IF jsonb_typeof(transcript) = 'array' THEN
        FOR segment IN SELECT * FROM jsonb_array_elements(transcript)
        LOOP
            -- Extract 'text' field from each segment
            IF segment ? 'text' THEN
                result := result || ' ' || (segment->>'text');
            -- Also try 'content' field as fallback
            ELSIF segment ? 'content' THEN
                result := result || ' ' || (segment->>'content');
            END IF;
        END LOOP;
    END IF;

    RETURN TRIM(result);
END;
$$ LANGUAGE plpgsql IMMUTABLE;

-- Add search vector column
ALTER TABLE gong_calls ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_gong_calls_search_vector ON gong_calls USING GIN(search_vector);

-- Create trigger function to automatically update search vector
-- Weights: A = title (highest), B = brief (AI summary), C = transcript
CREATE OR REPLACE FUNCTION gong_calls_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.brief, '')), 'B') ||
        setweight(to_tsvector('english', extract_gong_transcript_text(NEW.transcript)), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to update search vector on insert or update
CREATE TRIGGER gong_calls_search_vector_update
    BEFORE INSERT OR UPDATE OF title, brief, transcript
    ON gong_calls
    FOR EACH ROW
    EXECUTE FUNCTION gong_calls_search_vector_trigger();

-- Backfill existing records
UPDATE gong_calls SET search_vector =
    setweight(to_tsvector('english', COALESCE(title, '')), 'A') ||
    setweight(to_tsvector('english', COALESCE(brief, '')), 'B') ||
    setweight(to_tsvector('english', extract_gong_transcript_text(transcript)), 'C');
