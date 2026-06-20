-- Make interaction_id nullable in interaction_chunks to support architecture_doc chunks
-- which don't have a parent interaction record

-- Drop the existing foreign key constraint
ALTER TABLE interaction_chunks DROP CONSTRAINT interaction_chunks_interaction_id_fkey;

-- Make the column nullable
ALTER TABLE interaction_chunks ALTER COLUMN interaction_id DROP NOT NULL;

-- Re-add the foreign key constraint (still enforced when not null)
ALTER TABLE interaction_chunks
    ADD CONSTRAINT interaction_chunks_interaction_id_fkey
    FOREIGN KEY (interaction_id) REFERENCES interactions(id) ON DELETE CASCADE;
