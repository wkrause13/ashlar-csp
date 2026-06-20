-- Revert role column and rename back to user_id

-- Drop the constraint
ALTER TABLE public.api_keys DROP CONSTRAINT IF EXISTS api_keys_role_check;

-- Drop the role column
ALTER TABLE public.api_keys DROP COLUMN IF EXISTS role;

-- Rename back to user_id
ALTER TABLE public.api_keys RENAME COLUMN created_by_user_id TO user_id;

-- Recreate original index
DROP INDEX IF EXISTS idx_api_keys_created_by_user_id;
CREATE INDEX idx_api_keys_user_id ON public.api_keys(user_id) WHERE revoked_at IS NULL;

-- Restore original comments
COMMENT ON TABLE public.api_keys IS 'API keys for programmatic authentication. Keys inherit role from associated user.';
