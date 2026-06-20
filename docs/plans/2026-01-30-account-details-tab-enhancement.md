# Account Details Tab Enhancement

## Overview

Enhance the DetailsTab on the account details page to comprehensively display all synced Account fields, organized into logical sections with appropriate editing experiences based on data types.

## Goals

1. Display all synced Account fields (not just a curated subset)
2. Organize fields into logical sections with search functionality
3. Provide appropriate editing controls based on data types
4. Use sync direction to determine editability (bidirectional = editable)

## Database Changes

Update 7 field mappings to `bidirectional` to enable editing and sync back to Salesforce:

```sql
UPDATE field_mappings SET direction = 'bidirectional'
WHERE object_name = 'Account' AND sf_field_name IN (
  'solocs_CS_Comments__c',
  'Sync_Cadence__c',
  'CS_Top_30__c',
  'Success_Plan_URL__c',
  'Production_Status__c',
  'Production_Status_Notes__c',
  'Lifecycle_Phase__c'
);
```

## Editability Rules

1. **Bidirectional fields** → editable (syncs back to Salesforce)
2. **Local-only fields** (csmHealthScore, csmRenewalNotes, csmChurnExpected, csmExpansionExpected, csmCommercialResponsibility) → editable
3. **Receive/none fields** → read-only

## Field Type Mapping

| DB Type | Edit Type | Control |
|---------|-----------|---------|
| `text` (short) | `text` | Single-line Input |
| `text` (long/notes) | `textarea` | Multi-line textarea |
| `boolean` | `boolean` | Toggle/checkbox |
| `numeric` / `integer` | `number` | Number input |
| `date` | `date` | Native date picker |
| URL fields | `url` | URL input + external link |
| csmHealthScore | `healthScore` | 1-5 dropdown with labels |

## Section Organization

### Core (4 fields)
| Field | Type | Editable |
|-------|------|----------|
| name | text | no |
| website | url | no |
| description | textarea | no |
| sourceId | text | no |

### Ownership (5 fields)
| Field | Type | Editable |
|-------|------|----------|
| csmOwner | text | no |
| cseOwner | text | yes |
| csaOwner | text | no |
| ownerEmail | text | no |
| ownerName | text | no |

### Customer Success (9 fields)
| Field | Type | Editable |
|-------|------|----------|
| csmHealthScore | healthScore | yes (local) |
| csComments | textarea | yes |
| syncCadence | text | yes |
| csTop30 | boolean | yes |
| successPlanUrl | url | yes |
| enhancedSupportPresent | boolean | no |
| nextCsMeetingDate | date | no |
| csmRenewalNotes | textarea | yes (local) |
| implementationOwnerRole | text | no |

### Status (3 fields)
| Field | Type | Editable |
|-------|------|----------|
| productionStatus | text | yes |
| productionStatusNotes | textarea | yes |
| lifecyclePhase | text | yes |

### Technical (7 fields)
| Field | Type | Editable |
|-------|------|----------|
| architectureNotesProfileLink | url | no |
| cloudProviders | text | yes |
| productsInProduction | text | no |
| featuresUtilized | text | yes |
| businessUseCases | textarea | yes |
| observabilitySolutions | text | yes |
| clusterPoolSizeCores | text | no |

### ICP & Scoring (7 fields)
| Field | Type | Editable |
|-------|------|----------|
| icpFireLabel | text | no |
| icpIntentLabel | text | no |
| icpEngagementLabel | text | no |
| icpRecency | number | no |
| propensityType | text | no |
| churn | boolean | no |
| accountRating | text | no |

### Communication (2 fields)
| Field | Type | Editable |
|-------|------|----------|
| corpSlackChannels | textarea | no |
| publicSlackChannels | textarea | no |

### Reference & Legal (6 fields)
| Field | Type | Editable |
|-------|------|----------|
| referenceAssetsStatus | text | no |
| assetNotes | textarea | no |
| logoUsage | text | no |
| legalNotes | textarea | no |
| legalNotesLastUpdated | date | no |
| lastReferenceStatusChange | date | no |

### Territory (5 fields)
| Field | Type | Editable |
|-------|------|----------|
| territoryName | text | no |
| territoryRegion | text | no |
| region | text | no |
| billingState | text | no |
| geoAreaPuddle | text | no |

## Implementation Files

1. **New migration** - `db/migrations/0XX_update_account_bidirectional_fields.up.sql`
   - Updates 7 field mappings to `bidirectional`
   - Corresponding `.down.sql` to revert

2. **DetailsTab.tsx** - `web/src/components/account/tabs/DetailsTab.tsx`
   - Expand `fieldConfigs` from 29 → 44 fields (4 fields deferred - see follow-up)
   - Add 9 sections (up from 8)
   - Update `sectionDescriptions` and `sectionOrder`

3. **types.ts** - `web/src/api/types.ts`
   - Verify `Company` interface has all fields
   - Update `UpdateCompanyRequest` for new editable fields

4. **Backend** - Check update endpoint handles new bidirectional fields
   - May need to update `db/queries/companies.sql`

## UI Components

Uses existing components:
- `Input` for text, number, date, url
- `Switch` or checkbox for boolean
- `Select` for healthScore
- `textarea` element for long text

No new dependencies required.

## Follow-up Work

The following 4 fields exist in the database but are not yet exposed in the API Company struct:
- `nextCsMeetingDate` (date, Customer Success section)
- `icpRecency` (number, ICP & Scoring section)
- `legalNotesLastUpdated` (date, Reference & Legal section)
- `lastReferenceStatusChange` (date, Reference & Legal section)

To add these fields, update:
1. `internal/api/company_handlers.go` - Add fields to `Company` struct and `toAPICompany` function
2. `web/src/api/types.ts` - Add fields to `Company` interface
3. `web/src/components/account/tabs/DetailsTab.tsx` - Add fields to `fieldConfigs` and add `date`/`number` type handlers
