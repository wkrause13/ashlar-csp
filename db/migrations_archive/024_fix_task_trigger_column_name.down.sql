-- Revert to the old trigger function (would only work if column is renamed back)
CREATE OR REPLACE FUNCTION update_task_local_last_modified()
RETURNS TRIGGER AS $$
BEGIN
    IF (TG_OP = 'UPDATE' AND
        (OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified) AND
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
