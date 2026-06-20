-- Google Workspace Integration Tables
-- Stores OAuth2 credentials and synced Gmail/Calendar data

-- Google integrations table for OAuth2 tokens and sync cursors
CREATE TABLE google_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- User identification (can be linked to a users table later)
    -- For now, we use the connected email as the unique identifier
    connected_email TEXT NOT NULL UNIQUE,

    -- OAuth2 tokens (encrypted at rest via application layer)
    access_token TEXT NOT NULL,
    refresh_token TEXT NOT NULL,
    token_expiry TIMESTAMPTZ NOT NULL,

    -- Sync cursors for incremental syncing
    gmail_history_id TEXT,  -- Gmail History API cursor
    calendar_sync_token TEXT,  -- Calendar API sync token

    -- Sync metadata
    last_gmail_sync_at TIMESTAMPTZ,
    last_calendar_sync_at TIMESTAMPTZ,

    -- Integration status
    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_google_integrations_email ON google_integrations(connected_email);
CREATE INDEX idx_google_integrations_active ON google_integrations(is_active) WHERE is_active = TRUE;

-- Gmail emails table
CREATE TABLE gmail_emails (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Link to integration
    integration_id UUID NOT NULL REFERENCES google_integrations(id) ON DELETE CASCADE,

    -- Google identifiers
    message_id TEXT NOT NULL,  -- Gmail message ID
    thread_id TEXT NOT NULL,   -- Gmail thread ID

    -- Email metadata
    from_address TEXT NOT NULL,
    to_addresses TEXT[] NOT NULL DEFAULT '{}',
    cc_addresses TEXT[] DEFAULT '{}',
    bcc_addresses TEXT[] DEFAULT '{}',
    subject TEXT,
    snippet TEXT,  -- Gmail's pre-computed snippet

    -- Email content
    body_text TEXT,
    body_html TEXT,

    -- Labels and categorization
    label_ids TEXT[] DEFAULT '{}',

    -- Timestamps from Gmail
    received_at TIMESTAMPTZ NOT NULL,
    internal_date TIMESTAMPTZ,  -- Gmail's internal date (epoch ms)

    -- Link to company (optional, for association with accounts)
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Ensure unique message per integration
    CONSTRAINT gmail_emails_unique UNIQUE (integration_id, message_id)
);

CREATE INDEX idx_gmail_emails_integration ON gmail_emails(integration_id);
CREATE INDEX idx_gmail_emails_thread ON gmail_emails(thread_id);
CREATE INDEX idx_gmail_emails_from ON gmail_emails(from_address);
CREATE INDEX idx_gmail_emails_received ON gmail_emails(received_at DESC);
CREATE INDEX idx_gmail_emails_company ON gmail_emails(company_id) WHERE company_id IS NOT NULL;
-- GIN index for array fields (useful for label filtering)
CREATE INDEX idx_gmail_emails_labels ON gmail_emails USING GIN (label_ids);
CREATE INDEX idx_gmail_emails_to ON gmail_emails USING GIN (to_addresses);

-- Calendar events table
CREATE TABLE google_calendar_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Link to integration
    integration_id UUID NOT NULL REFERENCES google_integrations(id) ON DELETE CASCADE,

    -- Google identifiers
    event_id TEXT NOT NULL,  -- Google Calendar event ID
    calendar_id TEXT NOT NULL DEFAULT 'primary',  -- Which calendar this event is from

    -- Event details
    title TEXT,
    description TEXT,
    location TEXT,

    -- Timing
    start_time TIMESTAMPTZ,
    end_time TIMESTAMPTZ,
    is_all_day BOOLEAN NOT NULL DEFAULT FALSE,
    timezone TEXT,

    -- Recurrence (stores the RRULE if recurring)
    recurrence TEXT[],
    recurring_event_id TEXT,  -- Parent event ID if this is an instance

    -- Attendees stored as JSONB for flexibility
    -- Structure: [{"email": "...", "displayName": "...", "responseStatus": "accepted|declined|tentative|needsAction", "organizer": bool}]
    attendees JSONB DEFAULT '[]'::jsonb,

    -- Organizer info
    organizer_email TEXT,
    organizer_display_name TEXT,

    -- Status
    status TEXT NOT NULL DEFAULT 'confirmed',  -- confirmed, tentative, cancelled

    -- Links
    html_link TEXT,  -- Link to view in Google Calendar
    hangout_link TEXT,  -- Google Meet link if present

    -- Visibility and transparency
    visibility TEXT DEFAULT 'default',  -- default, public, private, confidential
    transparency TEXT DEFAULT 'opaque',  -- opaque (busy), transparent (free)

    -- Link to company (optional, for association with accounts)
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,

    -- Timestamps from Google
    google_created_at TIMESTAMPTZ,
    google_updated_at TIMESTAMPTZ,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Ensure unique event per integration and calendar
    CONSTRAINT calendar_events_unique UNIQUE (integration_id, calendar_id, event_id)
);

CREATE INDEX idx_calendar_events_integration ON google_calendar_events(integration_id);
CREATE INDEX idx_calendar_events_start ON google_calendar_events(start_time);
CREATE INDEX idx_calendar_events_end ON google_calendar_events(end_time);
CREATE INDEX idx_calendar_events_status ON google_calendar_events(status);
CREATE INDEX idx_calendar_events_company ON google_calendar_events(company_id) WHERE company_id IS NOT NULL;
CREATE INDEX idx_calendar_events_recurring ON google_calendar_events(recurring_event_id) WHERE recurring_event_id IS NOT NULL;
-- GIN index for attendees search
CREATE INDEX idx_calendar_events_attendees ON google_calendar_events USING GIN (attendees);

-- Triggers for updated_at
CREATE TRIGGER update_google_integrations_updated_at
    BEFORE UPDATE ON google_integrations
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_gmail_emails_updated_at
    BEFORE UPDATE ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_calendar_events_updated_at
    BEFORE UPDATE ON google_calendar_events
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
