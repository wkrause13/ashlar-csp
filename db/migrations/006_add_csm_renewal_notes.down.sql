-- Remove csm_renewal_notes column from companies table
ALTER TABLE companies DROP COLUMN IF EXISTS csm_renewal_notes;
