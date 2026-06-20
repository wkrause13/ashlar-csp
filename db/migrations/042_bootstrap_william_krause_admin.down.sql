-- Rollback bootstrap admin user role assignment.
-- Note: This demotes william.krause@solo.io if they currently have role=admin.

UPDATE users
SET role = 'pending',
    updated_at = NOW()
WHERE email = 'william.krause@solo.io'
  AND role = 'admin';

