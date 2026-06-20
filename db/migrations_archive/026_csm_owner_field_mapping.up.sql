-- Add missing CSM_Owner__c field mapping
-- The csm_owner column was added in migration 021, but the field mapping was missing
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction)
VALUES ('Account', 'CSM_Owner__c', 'csm_owner', 'receive')
ON CONFLICT (object_name, sf_field_name) DO NOTHING;
