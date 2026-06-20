-- Set Lifecycle_Phase__c to 'none' direction since this field does not exist in Salesforce
-- The lifecycle_phase column is local-only and should not be synced
UPDATE field_mappings
SET direction = 'none', updated_at = NOW()
WHERE object_name = 'Account'
  AND sf_field_name = 'Lifecycle_Phase__c';
