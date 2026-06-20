-- Bootstrap admin user for initial access / approvals.
-- This ensures william.krause@solo.io is an admin even if the first login would otherwise default to pending.

INSERT INTO users (
    email,
    role,
    source,
    source_id,
    is_active
) VALUES (
    'william.krause@solo.io',
    'admin',
    'sso',
    'william.krause@solo.io',
    TRUE
)
ON CONFLICT (email) DO UPDATE
SET
    role = 'admin',
    is_active = TRUE,
    updated_at = NOW();

