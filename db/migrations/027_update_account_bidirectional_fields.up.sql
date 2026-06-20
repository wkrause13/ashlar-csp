-- Update Account field mappings to bidirectional to enable editing and sync back to Salesforce
-- Note: Lifecycle_Phase__c removed - field does not exist in Salesforce (local-only field)
UPDATE field_mappings
SET direction = 'bidirectional', updated_at = NOW()
WHERE object_name = 'Account'
  AND sf_field_name IN (
    'solocs_CS_Comments__c',
    'Sync_Cadence__c',
    'CS_Top_30__c',
    'Success_Plan_URL__c',
    'Production_Status__c',
    'Production_Status_Notes__c'
  );
