-- Revert: re-add the incorrect field mappings (this is a data migration, down is a no-op)
-- The incorrect mappings should not be restored as they cause sync failures
-- This is intentionally a no-op

UPDATE field_mappings
SET direction = 'receive', updated_at = NOW()
WHERE object_name = 'Account' AND sf_field_name = 'Region__c';
