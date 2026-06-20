-- Add role column to users table
ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user';

-- Add check constraint for valid roles
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'user'));

-- Create index for role queries
CREATE INDEX idx_users_role ON users(role);

-- Set initial admin users
UPDATE users SET role = 'admin' WHERE email IN ('william.krause@solo.io', 'beau.selisker@solo.io');
