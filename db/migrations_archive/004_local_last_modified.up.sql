-- Add local_last_modified column to track when fields were changed locally
-- This is used for bidirectional sync to determine which value should win

ALTER TABLE companies ADD COLUMN local_last_modified TIMESTAMPTZ;

-- Create index for efficient queries
CREATE INDEX idx_companies_local_last_modified ON companies(local_last_modified);

-- Add a trigger to automatically set local_last_modified when a company is updated
-- but NOT when the update comes from a Salesforce sync (detected by sf_last_modified changing)
CREATE OR REPLACE FUNCTION update_local_last_modified()
RETURNS TRIGGER AS $$
BEGIN
    -- Only update local_last_modified if sf_last_modified hasn't changed
    -- (meaning this is a local update, not a sync from Salesforce)
    IF OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified THEN
        NEW.local_last_modified = NOW();
    END IF;
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TRIGGER set_local_last_modified
    BEFORE UPDATE ON companies
    FOR EACH ROW
    EXECUTE FUNCTION update_local_last_modified();
