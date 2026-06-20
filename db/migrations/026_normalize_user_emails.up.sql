-- Normalize user emails to lowercase for case-insensitive matching
-- This migration:
-- 1. Merges duplicate users caused by case-sensitivity issues
-- 2. Normalizes all emails to lowercase

-- First, handle the specific duplicate for leon.nunes@solo.io
-- Keep the approved user (role != 'pending'), delete the pending duplicate
DELETE FROM users
WHERE id IN (
    SELECT u.id
    FROM users u
    WHERE LOWER(u.email) = 'leon.nunes@solo.io'
    AND u.role = 'pending'
    AND EXISTS (
        SELECT 1 FROM users u2
        WHERE LOWER(u2.email) = LOWER(u.email)
        AND u2.id != u.id
        AND u2.role != 'pending'
    )
);

-- For any other case-sensitivity duplicates, keep the one with the most recent login
-- or the one that's not pending, and delete the others
DELETE FROM users
WHERE id IN (
    SELECT u.id
    FROM users u
    WHERE EXISTS (
        SELECT 1 FROM users u2
        WHERE LOWER(u2.email) = LOWER(u.email)
        AND u2.id != u.id
        AND (
            -- Keep the one that's been used (has login) over one that hasn't
            (u2.last_login_at IS NOT NULL AND u.last_login_at IS NULL)
            OR
            -- If both have logins, keep the more recent one
            (u2.last_login_at IS NOT NULL AND u.last_login_at IS NOT NULL AND u2.last_login_at > u.last_login_at)
            OR
            -- If neither has logins, keep the non-pending one
            (u2.last_login_at IS NULL AND u.last_login_at IS NULL AND u2.role != 'pending' AND u.role = 'pending')
            OR
            -- If all else equal, keep the older record (first created)
            (u2.last_login_at IS NULL AND u.last_login_at IS NULL AND u2.role = u.role AND u2.created_at < u.created_at)
        )
    )
);

-- Now normalize all remaining emails to lowercase
UPDATE users
SET email = LOWER(email),
    source_id = CASE WHEN source = 'sso' THEN LOWER(source_id) ELSE source_id END,
    updated_at = NOW()
WHERE email != LOWER(email);
