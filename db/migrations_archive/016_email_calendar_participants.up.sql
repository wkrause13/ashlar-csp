-- Email participants table to link email addresses to end_users
CREATE TABLE IF NOT EXISTS gmail_email_participants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES gmail_emails(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    name TEXT,
    participant_type TEXT NOT NULL CHECK (participant_type IN ('from', 'to', 'cc', 'bcc')),
    end_user_id UUID REFERENCES end_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(email_id, email, participant_type)
);

CREATE INDEX idx_gmail_email_participants_email_id ON gmail_email_participants(email_id);
CREATE INDEX idx_gmail_email_participants_email ON gmail_email_participants(email);
CREATE INDEX idx_gmail_email_participants_end_user_id ON gmail_email_participants(end_user_id) WHERE end_user_id IS NOT NULL;

-- Calendar event attendees table to link attendees to end_users
CREATE TABLE IF NOT EXISTS calendar_event_attendees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES google_calendar_events(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    display_name TEXT,
    response_status TEXT,
    is_organizer BOOLEAN NOT NULL DEFAULT false,
    is_self BOOLEAN NOT NULL DEFAULT false,
    end_user_id UUID REFERENCES end_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(event_id, email)
);

CREATE INDEX idx_calendar_event_attendees_event_id ON calendar_event_attendees(event_id);
CREATE INDEX idx_calendar_event_attendees_email ON calendar_event_attendees(email);
CREATE INDEX idx_calendar_event_attendees_end_user_id ON calendar_event_attendees(end_user_id) WHERE end_user_id IS NOT NULL;
