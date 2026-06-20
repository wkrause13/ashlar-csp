-- Update any existing field mappings where the Salesforce field name ends in '__c'
-- to be marked as custom fields.
UPDATE field_mappings 
SET is_custom = TRUE 
WHERE sf_field_name LIKE '%__c';
