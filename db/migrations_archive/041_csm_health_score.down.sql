-- Remove CSM Health Score column from companies table
ALTER TABLE companies DROP CONSTRAINT IF EXISTS csm_health_score_range;
ALTER TABLE companies DROP COLUMN IF EXISTS csm_health_score;

