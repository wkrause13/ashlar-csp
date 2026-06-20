-- Revert Lifecycle_Phase__c back to 'receive' direction
UPDATE field_mappings
SET direction = 'receive', updated_at = NOW()
WHERE object_name = 'Account'
  AND sf_field_name = 'Lifecycle_Phase__c';
