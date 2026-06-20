-- Add 'pending' to the allowed roles
-- First drop the existing constraint, then add a new one with 'pending' included
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'user', 'pending'));

-- Change the default role for new users to 'pending'
ALTER TABLE users ALTER COLUMN role SET DEFAULT 'pending';

-- Note: Existing users keep their current roles (admin/user)
-- Only NEW users will get 'pending' as their default role
