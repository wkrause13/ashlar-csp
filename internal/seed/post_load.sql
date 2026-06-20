-- post_load.sql — idempotent fixups applied automatically after the bulk seed
-- load (see LoadIntoDB). Safe to run any number of times; safe to run against a
-- correctly-exported seed (every statement is a no-op when nothing needs fixing).
--
-- Why this exists: the seed exporter anonymizes companies.raw. Dumps produced
-- before the exporter learned to preserve the Type discriminator blanked raw to
-- '{}', which dropped raw->>'Type'. The whole app defines a customer as
-- raw->>'Type' = 'customer' (used in ~12 query files), so a blanked raw makes
-- every customer-scoped view — portfolio totals, ARR, renewals, at-risk — count
-- zero even though the company/health/opportunity rows are all present.
--
-- This backfills Type ONLY where it is missing, so real exported values
-- (Customer / Prospect / Partner / ...) are never clobbered once the exporter
-- fix has flowed through. New dumps make this a no-op.
UPDATE companies
SET raw = COALESCE(raw, '{}'::jsonb) || '{"Type":"Customer"}'::jsonb
WHERE NULLIF(TRIM(COALESCE(raw->>'Type', '')), '') IS NULL;

-- The exporter writes tasks.goal_id values but does not export account_goals,
-- so the load (run with FK checks disabled) leaves dangling references. Null the
-- orphans so the FK is satisfied. No-op once account_goals is exported.
UPDATE tasks
SET goal_id = NULL
WHERE goal_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM account_goals g WHERE g.id = tasks.goal_id);
