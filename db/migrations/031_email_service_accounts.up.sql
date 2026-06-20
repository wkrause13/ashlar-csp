-- Email service accounts for bulk email sending
-- These are shared Gmail accounts that admins can connect and grant access to users

CREATE TABLE email_service_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    access_token TEXT NOT NULL,
    refresh_token TEXT NOT NULL,
    token_expiry TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_email_service_accounts_active ON email_service_accounts(is_active) WHERE is_active = true;
CREATE INDEX idx_email_service_accounts_email ON email_service_accounts(email);

-- Trigger to update updated_at timestamp
CREATE TRIGGER update_email_service_accounts_updated_at
    BEFORE UPDATE ON email_service_accounts
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Junction table for user access to service accounts
CREATE TABLE service_account_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_account_id UUID NOT NULL REFERENCES email_service_accounts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    granted_by_user_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(service_account_id, user_id)
);

CREATE INDEX idx_service_account_users_service_account ON service_account_users(service_account_id);
CREATE INDEX idx_service_account_users_user ON service_account_users(user_id);

-- Add service account tracking to campaigns
ALTER TABLE bulk_email_campaigns
ADD COLUMN service_account_id UUID REFERENCES email_service_accounts(id) ON DELETE SET NULL;

CREATE INDEX idx_bulk_email_campaigns_service_account ON bulk_email_campaigns(service_account_id);
