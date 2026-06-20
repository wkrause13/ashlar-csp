-- Revert to original trigger
CREATE OR REPLACE FUNCTION update_local_last_modified()
RETURNS TRIGGER AS $$
BEGIN
    -- Only update local_last_modified if sf_last_modified hasn't changed
    IF OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified THEN
        NEW.local_last_modified = NOW();
    END IF;
    RETURN NEW;
END;
$$ language 'plpgsql';
