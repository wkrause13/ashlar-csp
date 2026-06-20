-- Revert the trigger function to the original version without AI exclusion awareness
CREATE OR REPLACE FUNCTION public.update_local_last_modified() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    -- Only update local_last_modified if:
    -- 1. sf_last_modified hasn't changed (meaning this is a local update, not a sync from Salesforce)
    -- 2. OLD.local_last_modified equals NEW.local_last_modified (meaning it wasn't explicitly changed)
    --    If someone explicitly sets local_last_modified (including to NULL), we respect that value
    IF OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified
       AND OLD.local_last_modified IS NOT DISTINCT FROM NEW.local_last_modified THEN
        NEW.local_last_modified = NOW();
    END IF;
    RETURN NEW;
END;
$$;