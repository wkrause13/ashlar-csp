-- Revert: make interaction_id NOT NULL again
-- Must delete architecture doc chunks first since they have NULL interaction_id

-- Delete architecture doc chunks (they don't have parent interactions)
DELETE FROM interaction_chunks WHERE source_type = 'architecture_doc';

-- Drop the foreign key constraint
ALTER TABLE interaction_chunks DROP CONSTRAINT interaction_chunks_interaction_id_fkey;

-- Make the column NOT NULL
ALTER TABLE interaction_chunks ALTER COLUMN interaction_id SET NOT NULL;

-- Re-add the foreign key constraint
ALTER TABLE interaction_chunks
    ADD CONSTRAINT interaction_chunks_interaction_id_fkey
    FOREIGN KEY (interaction_id) REFERENCES interactions(id) ON DELETE CASCADE;
