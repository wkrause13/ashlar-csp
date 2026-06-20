-- Fix the task local_last_modified trigger to use the renamed column
-- Migration 018 renamed sf_last_modified to asana_last_modified, but the trigger wasn't updated

CREATE OR REPLACE FUNCTION update_task_local_last_modified()
RETURNS TRIGGER AS $$
BEGIN
    -- Only set local_last_modified if asana_last_modified is not being updated
    -- This prevents the trigger from firing during sync from external sources
    IF (TG_OP = 'UPDATE' AND
        (OLD.asana_last_modified IS NOT DISTINCT FROM NEW.asana_last_modified) AND
        (OLD.action IS DISTINCT FROM NEW.action OR
         OLD.description IS DISTINCT FROM NEW.description OR
         OLD.status IS DISTINCT FROM NEW.status OR
         OLD.due_date IS DISTINCT FROM NEW.due_date OR
         OLD.priority IS DISTINCT FROM NEW.priority OR
         OLD.date_done IS DISTINCT FROM NEW.date_done OR
         OLD.company_id IS DISTINCT FROM NEW.company_id)) THEN
        NEW.local_last_modified = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
