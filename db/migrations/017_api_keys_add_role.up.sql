-- Add role column and rename user_id to created_by_user_id for clarity
-- Keys now have their own role instead of inheriting from user

-- Rename user_id to created_by_user_id to clarify it's for audit, not permissions
ALTER TABLE public.api_keys RENAME COLUMN user_id TO created_by_user_id;

-- Add role column with default 'user' for existing keys
ALTER TABLE public.api_keys ADD COLUMN role text NOT NULL DEFAULT 'user';

-- Add constraint to ensure valid roles
ALTER TABLE public.api_keys ADD CONSTRAINT api_keys_role_check CHECK (role IN ('admin', 'user'));

-- Drop old index and create new one with renamed column
DROP INDEX IF EXISTS idx_api_keys_user_id;
CREATE INDEX idx_api_keys_created_by_user_id ON public.api_keys(created_by_user_id) WHERE revoked_at IS NULL;

-- Update comments
COMMENT ON TABLE public.api_keys IS 'API keys for programmatic authentication. Keys have their own role independent of creator.';
COMMENT ON COLUMN public.api_keys.created_by_user_id IS 'User who created this key (for audit purposes)';
COMMENT ON COLUMN public.api_keys.role IS 'Permission level: admin or user';
