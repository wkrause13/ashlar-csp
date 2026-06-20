-- Add api_keys table for programmatic API authentication
CREATE TABLE public.api_keys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    name text NOT NULL,
    key_hash text NOT NULL,
    encrypted_key text NOT NULL,
    expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    last_used_at timestamp with time zone,
    user_agent text,
    ip_address text,
    PRIMARY KEY (id),
    CONSTRAINT fk_api_keys_user FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE
);

-- Index for looking up keys by hash (used on every API request)
CREATE INDEX idx_api_keys_key_hash ON public.api_keys(key_hash) WHERE revoked_at IS NULL;

-- Index for finding user's active keys
CREATE INDEX idx_api_keys_user_id ON public.api_keys(user_id) WHERE revoked_at IS NULL;

-- Index for cleanup of expired keys
CREATE INDEX idx_api_keys_expires_at ON public.api_keys(expires_at) WHERE revoked_at IS NULL AND expires_at IS NOT NULL;

COMMENT ON TABLE public.api_keys IS 'API keys for programmatic authentication. Keys inherit role from associated user.';
COMMENT ON COLUMN public.api_keys.key_hash IS 'SHA-256 hash of the API key for lookup';
COMMENT ON COLUMN public.api_keys.encrypted_key IS 'AES-GCM encrypted API key for admin viewing';
COMMENT ON COLUMN public.api_keys.expires_at IS 'Optional expiration date. NULL means no expiration.';
