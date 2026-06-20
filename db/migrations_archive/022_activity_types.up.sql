-- Activity Types (configured in Settings)
CREATE TABLE activity_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT,
    default_content TEXT,
    custom_fields JSONB DEFAULT '[]',
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Activity Logs (user-created activities)
CREATE TABLE activity_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id),
    activity_type_id UUID REFERENCES activity_types(id),
    subject TEXT,
    content TEXT,
    activity_date TIMESTAMPTZ DEFAULT NOW(),
    custom_field_values JSONB DEFAULT '{}',
    created_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Junction table for internal attendees (users)
CREATE TABLE activity_log_internal_attendees (
    activity_log_id UUID NOT NULL REFERENCES activity_logs(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id),
    PRIMARY KEY (activity_log_id, user_id)
);

-- Junction table for external attendees (contacts)
CREATE TABLE activity_log_external_attendees (
    activity_log_id UUID NOT NULL REFERENCES activity_logs(id) ON DELETE CASCADE,
    end_user_id UUID NOT NULL REFERENCES end_users(id),
    PRIMARY KEY (activity_log_id, end_user_id)
);

-- Indexes
CREATE INDEX idx_activity_logs_company ON activity_logs(company_id);
CREATE INDEX idx_activity_logs_type ON activity_logs(activity_type_id);
CREATE INDEX idx_activity_logs_date ON activity_logs(activity_date DESC);
CREATE INDEX idx_activity_logs_created_by ON activity_logs(created_by_user_id);
