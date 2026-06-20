-- Remove backfilled activity logs that have no created_by_user_id
-- (real user-created entries always have a user; backfilled ones don't)
DELETE FROM activity_logs
WHERE custom_field_values->>'system_type' = 'renewal_update'
  AND created_by_user_id IS NULL;

ALTER TABLE companies
    DROP COLUMN IF EXISTS csm_renewal_notes_updated_at;
