-- 072_create_architecture_doc_versions.up.sql
CREATE TABLE architecture_doc_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    architecture_doc_id UUID NOT NULL REFERENCES architecture_docs(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    content TEXT NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (architecture_doc_id, version_number)
);

CREATE INDEX idx_arch_doc_versions_doc
    ON architecture_doc_versions(architecture_doc_id, version_number DESC);

COMMENT ON TABLE architecture_doc_versions IS 'Immutable per-save snapshots of architecture_docs.content for history and revert.';
COMMENT ON COLUMN architecture_doc_versions.description IS 'Optional note. Auto-set to "Reverted to v{n}" when produced by a revert.';
