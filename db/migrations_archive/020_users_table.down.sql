-- Remove owner columns from companies
ALTER TABLE companies DROP COLUMN IF EXISTS owner_user_id;
ALTER TABLE companies DROP COLUMN IF EXISTS owner_name;

-- Drop users table
DROP TABLE IF EXISTS users;
