-- Rename sf_last_modified to asana_last_modified in tasks table
ALTER TABLE tasks RENAME COLUMN sf_last_modified TO asana_last_modified;

-- Rename sf_created_date to asana_created_date in tasks table
ALTER TABLE tasks RENAME COLUMN sf_created_date TO asana_created_date;
