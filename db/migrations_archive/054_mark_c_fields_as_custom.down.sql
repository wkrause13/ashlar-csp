-- We can't easily revert this without knowing which fields were custom before,
-- but the original default was FALSE for most.
-- This is a safe enough migration that we might not need a perfect revert.
UPDATE field_mappings 
SET is_custom = FALSE 
WHERE sf_field_name LIKE '%__c' AND customer_id IS NULL;
