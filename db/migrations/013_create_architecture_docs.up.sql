-- Create architecture_docs table for storing markdown documentation per account
-- Each account has exactly one architecture document, editable by CSMs
-- Content will be chunked and stored in interaction_chunks for vector search

CREATE TABLE architecture_docs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    content TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id),
    UNIQUE(company_id)
);

CREATE INDEX idx_architecture_docs_company_id ON architecture_docs(company_id);

COMMENT ON TABLE architecture_docs IS 'Stores one markdown architecture document per account. Content is chunked for vector search and loaded into AI chat context.';
COMMENT ON COLUMN architecture_docs.content IS 'Markdown-formatted architecture documentation';
COMMENT ON COLUMN architecture_docs.updated_by_user_id IS 'User who last updated the document';
