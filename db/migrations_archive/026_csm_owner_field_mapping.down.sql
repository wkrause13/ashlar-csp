-- Remove CSM_Owner__c field mapping
DELETE FROM field_mappings WHERE object_name = 'Account' AND sf_field_name = 'CSM_Owner__c';
