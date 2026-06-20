-- Add CSM Health Score column to companies table
-- Values: 1=Very Bad, 2=Bad, 3=Neutral, 4=Good, 5=Very Good
ALTER TABLE companies ADD COLUMN IF NOT EXISTS csm_health_score INTEGER;

-- Add constraint to ensure valid values (1-5)
ALTER TABLE companies ADD CONSTRAINT csm_health_score_range CHECK (csm_health_score IS NULL OR (csm_health_score >= 1 AND csm_health_score <= 5));

