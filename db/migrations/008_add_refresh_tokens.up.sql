-- Add refresh_tokens table for secure session management
CREATE TABLE public.refresh_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    last_used_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    user_agent text,
    ip_address text,
    PRIMARY KEY (id),
    CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE
);

-- Index for looking up tokens by hash (used on every refresh)
CREATE INDEX idx_refresh_tokens_token_hash ON public.refresh_tokens(token_hash) WHERE revoked_at IS NULL;

-- Index for finding user's active tokens
CREATE INDEX idx_refresh_tokens_user_id ON public.refresh_tokens(user_id) WHERE revoked_at IS NULL;

-- Index for cleanup of expired tokens
CREATE INDEX idx_refresh_tokens_expires_at ON public.refresh_tokens(expires_at) WHERE revoked_at IS NULL;
