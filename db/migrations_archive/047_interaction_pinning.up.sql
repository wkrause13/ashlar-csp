-- Add pinning support to interactions table
ALTER TABLE interactions
    ADD COLUMN is_pinned BOOLEAN NOT NULL DEFAULT FALSE;

-- Index for efficient querying of pinned items
CREATE INDEX idx_interactions_company_pinned ON interactions(company_id, is_pinned DESC, occurred_at DESC)
    WHERE is_pinned = TRUE;
