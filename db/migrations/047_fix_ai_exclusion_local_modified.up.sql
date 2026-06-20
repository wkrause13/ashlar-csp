-- Fix the local_last_modified trigger to not fire for AI exclusion field updates
-- AI exclusion fields are local-only and should never trigger the "Unsync'd" state

-- Drop and recreate the function with AI exclusion field awareness
CREATE OR REPLACE FUNCTION public.update_local_last_modified() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    has_syncable_changes BOOLEAN := FALSE;
BEGIN
    -- Only update local_last_modified if:
    -- 1. sf_last_modified hasn't changed (meaning this is a local update, not a sync from Salesforce)
    -- 2. OLD.local_last_modified equals NEW.local_last_modified (meaning it wasn't explicitly changed)
    -- 3. Fields other than local-only fields have changed

    IF OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified
       AND OLD.local_last_modified IS NOT DISTINCT FROM NEW.local_last_modified THEN

        -- Check if any syncable field changed (excluding local-only fields)
        -- Local-only fields that should NOT trigger unsync'd state:
        -- - ai_excluded, ai_exclusion_restrictions: AI exclusion settings
        -- - deleted_at, sf_is_deleted: deletion tracking fields
        -- - created_at, updated_at: automatic timestamp fields

        -- Use JSON to compare all fields except the local-only ones
        has_syncable_changes := (
            to_jsonb(OLD.*) - ARRAY['ai_excluded', 'ai_exclusion_restrictions',
                                     'deleted_at', 'sf_is_deleted',
                                     'created_at', 'updated_at',
                                     'local_last_modified', 'sf_last_modified']
        ) IS DISTINCT FROM (
            to_jsonb(NEW.*) - ARRAY['ai_excluded', 'ai_exclusion_restrictions',
                                     'deleted_at', 'sf_is_deleted',
                                     'created_at', 'updated_at',
                                     'local_last_modified', 'sf_last_modified']
        );

        IF has_syncable_changes THEN
            NEW.local_last_modified = NOW();
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

-- Clear local_last_modified for the 7 companies where we just added AI exclusions
-- This removes the "Unsync'd" badge since only AI exclusion was changed
UPDATE companies
SET local_last_modified = NULL
WHERE id IN (
    'f37404f5-0212-4d9b-b1f1-3fa382e44ea7', -- Apple
    '71d3926d-f0b3-4177-92cf-d6a4b3d35eeb', -- Hinge Health
    '576e12ab-085e-433b-93d5-4938718a193a', -- PepsiCo
    '7cb87cce-5d5e-4ded-8f5a-55c43cdadb0a', -- Fiserv
    '9473d73c-857c-4e86-988f-2bdb2d2f191f', -- Sephora
    'a536f22f-1812-45c0-be02-2bb04957a496', -- Kyndryl
    'e417ed69-8200-409a-a894-a52f52a7d789'  -- HSBC
);