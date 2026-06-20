-- Add csm_renewal_notes_updated_at to cache the timestamp of the latest renewal update
ALTER TABLE companies
    ADD COLUMN IF NOT EXISTS csm_renewal_notes_updated_at TIMESTAMPTZ;

-- Backfill: create renewal_update activity log entries for companies that have
-- csm_renewal_notes set directly (before the activity log system) but no
-- corresponding renewal_update activity log.
INSERT INTO activity_logs (company_id, subject, content, activity_date, custom_field_values, created_at, updated_at)
SELECT
    c.id,
    'Renewal Update',
    c.csm_renewal_notes,
    COALESCE(c.updated_at, NOW()),
    '{"system_type": "renewal_update"}'::jsonb,
    COALESCE(c.updated_at, NOW()),
    COALESCE(c.updated_at, NOW())
FROM companies c
WHERE c.csm_renewal_notes IS NOT NULL
  AND c.csm_renewal_notes != ''
  AND NOT EXISTS (
    SELECT 1 FROM activity_logs al
    WHERE al.company_id = c.id
      AND al.custom_field_values->>'system_type' = 'renewal_update'
  );

-- Now set csm_renewal_notes_updated_at from the latest renewal_update activity log
-- (covers both pre-existing activity logs and the ones we just backfilled)
UPDATE companies c
SET csm_renewal_notes_updated_at = sub.activity_date
FROM (
    SELECT DISTINCT ON (company_id)
        company_id,
        activity_date
    FROM activity_logs
    WHERE custom_field_values->>'system_type' = 'renewal_update'
    ORDER BY company_id, activity_date DESC, id DESC
) sub
WHERE c.id = sub.company_id;
