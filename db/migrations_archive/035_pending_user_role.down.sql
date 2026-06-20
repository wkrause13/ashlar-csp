-- Revert pending users to regular users before removing the constraint
UPDATE users SET role = 'user' WHERE role = 'pending';

-- Restore the original constraint without 'pending'
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'user'));

-- Restore the default role to 'user'
ALTER TABLE users ALTER COLUMN role SET DEFAULT 'user';
