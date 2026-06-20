-- Fix incorrect Salesforce field names in field_mappings table
-- These field names don't exist in Salesforce and need to be removed
-- The correct mappings already exist, so we just delete the incorrect ones

-- Delete incorrect mappings (the correct ones with solocs_ prefix already exist)
DELETE FROM field_mappings
WHERE object_name = 'Account' AND sf_field_name IN (
    'Sync_Cadence__c',
    'Architecture_Notes_Profile_Link__c',
    'Next_CS_Meeting_Date__c',
    'Features_Utilized__c',
    'Products_in_Production__c',
    'ICP_Fire_Label__c'
);

-- Region__c doesn't exist - set direction to 'none' to skip syncing
UPDATE field_mappings
SET direction = 'none', updated_at = NOW()
WHERE object_name = 'Account' AND sf_field_name = 'Region__c';

-- Lifecycle_Phase__c doesn't exist - already handled by migration 028
