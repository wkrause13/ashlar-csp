-- Revert column renames
ALTER TABLE tasks RENAME COLUMN asana_last_modified TO sf_last_modified;
ALTER TABLE tasks RENAME COLUMN asana_created_date TO sf_created_date;
