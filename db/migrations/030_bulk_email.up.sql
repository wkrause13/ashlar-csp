-- db/migrations/030_bulk_email.up.sql

-- Campaign records: one per bulk send
CREATE TABLE bulk_email_campaigns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    subject_template TEXT NOT NULL,
    body_template TEXT NOT NULL,
    view_id UUID REFERENCES views(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'sending' CHECK (status IN ('sending', 'completed', 'partial')),
    total_recipients INT NOT NULL DEFAULT 0,
    success_count INT NOT NULL DEFAULT 0,
    failure_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bulk_email_campaigns_user_id ON bulk_email_campaigns(user_id);
CREATE INDEX idx_bulk_email_campaigns_status ON bulk_email_campaigns(status);

-- Per-recipient send tracking
CREATE TABLE bulk_email_recipients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES bulk_email_campaigns(id) ON DELETE CASCADE,
    end_user_id UUID REFERENCES end_users(id) ON DELETE SET NULL,
    email_address TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'bounced')),
    error_message TEXT,
    gmail_message_id TEXT,
    sent_at TIMESTAMPTZ
);

CREATE INDEX idx_bulk_email_recipients_campaign_id ON bulk_email_recipients(campaign_id);
CREATE INDEX idx_bulk_email_recipients_end_user_id ON bulk_email_recipients(end_user_id);
CREATE INDEX idx_bulk_email_recipients_status ON bulk_email_recipients(status);

-- Org-level rate limit settings (singleton row)
CREATE TABLE bulk_email_settings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    daily_send_limit INT NOT NULL DEFAULT 500,
    daily_send_count INT NOT NULL DEFAULT 0,
    count_reset_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed a default settings row
INSERT INTO bulk_email_settings (daily_send_limit, daily_send_count) VALUES (500, 0);
