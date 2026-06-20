# Account360 Territory Endpoint Contracts (For Review)

This document defines **field-by-field contracts** for Territory panels and maps each field to:

- **Primary source** (`gtmo_transforms` / `hivemind_web` / `customer360`)
- **Fallback source**
- **Current availability**

Scope: Territory page only.

---

## What exists today

### Already available endpoints

- `GET /api/account360/accounts`
- `GET /api/account360/territory-kpis`
- `GET /api/account360/owner`
- `GET /api/companies/{id}/activities`
- `GET /api/entities/opportunities` (generic entities query/list path in Customer360)
- `GET /api/tasks`

### Important current limitation

`/api/account360/territory-kpis` returns **stage-level aggregates** only:

- `pipelineByStage[]`
- `totalPipeline`
- `totalOpportunities`

It does **not** return per-account pipeline breakdown.

Source files:
- `hivemind_web/src/app/api/account360/territory-kpis/route.js`
- `customer360/internal/api/server.go` (Account360 proxy routes)

---

## Contract 1 — Pipeline Forecast

### Endpoint
`GET /api/account360/territory-pipeline-forecast?owner_email={email}`

### Response contract
```json
{
  "ownerId": "005xxxxxxxxxxxx",
  "ownerEmail": "user@solo.io",
  "totalPipeline": 7400000,
  "totalOpportunities": 18,
  "pipelineByStage": [
    {
      "stage": "Technical Alignment",
      "opportunityCount": 13,
      "pipelineAmount": 6600000,
      "avgDaysInStage": 128
    }
  ],
  "cachedAt": "2026-02-21T12:00:00Z"
}
```

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `ownerId` | hivemind_web (`territory-kpis`) | customer360 owner resolver | Available |
| `totalPipeline` | hivemind_web from gtmo_transforms/BQ | customer360 opportunity rollup | Available |
| `totalOpportunities` | hivemind_web from gtmo_transforms/BQ | customer360 opportunity count | Available |
| `pipelineByStage[].stage` | hivemind_web | customer360 opportunities | Available |
| `pipelineByStage[].opportunityCount` | hivemind_web | customer360 opportunities | Available |
| `pipelineByStage[].pipelineAmount` | hivemind_web | customer360 opportunities | Available |
| `pipelineByStage[].avgDaysInStage` | hivemind_web | derived in customer360 | Available |

---

## Contract 2 — Active Pipeline by Account

### Endpoint
`GET /api/account360/territory-accounts-pipeline?owner_email={email}`

### Response contract
```json
{
  "ownerId": "005xxxxxxxxxxxx",
  "ownerEmail": "user@solo.io",
  "totalAccountsWithPipeline": 19,
  "rows": [
    {
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Autodesk",
      "openOpportunityCount": 4,
      "totalPipelineValue": 1200000,
      "topStage": "Technical Alignment",
      "lastOpportunityCloseDate": "2026-05-30"
    }
  ]
}
```

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `accountId` | gtmo_transforms `sfdc_key_opportunity_append_fields` | customer360 opportunities | Available in data lake |
| `accountName` | gtmo_transforms account join | customer360 company/account join | Available in data lake |
| `openOpportunityCount` | gtmo_transforms opp filter | customer360 opp filter | Derivable |
| `totalPipelineValue` | gtmo_transforms (ARR rollup fields) | customer360 opp amount rollup | Derivable |
| `topStage` | gtmo_transforms | customer360 opp stage mode | Derivable |
| `lastOpportunityCloseDate` | gtmo_transforms | customer360 opp dates | Derivable |

### Notes
- This is the main missing contract for the current UI mismatch.
- Should be sourced from the same owner-scoped dataset as `territory-kpis`.

---

## Contract 3 — Opportunity Shelf Life

### Endpoint
`GET /api/account360/territory-opportunity-shelf-life?owner_email={email}`

### Response contract
```json
{
  "thresholdDaysByStage": {
    "Meeting Booked": 30,
    "Discovery": 90,
    "Tech Alignment": 180,
    "Prove Solution": 90
  },
  "rows": [
    {
      "opportunityId": "006xxxxxxxxxxxx",
      "opportunityName": "Gateway Entry",
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Frontier Airlines",
      "stage": "Discovery",
      "amount": 55000,
      "daysInCurrentStage": 42,
      "stageLimitDays": 90,
      "status": "Healthy",
      "currentStageLastReached": "2026-01-10",
      "lastOpportunityCloseDate": "2026-05-30",
      "lastInNeedsActivity": "2026-02-01",
      "daysPastNeedsActivity": 20,
      "needsActivityComplianceBad": true
    }
  ]
}
```

Optional row fields (when account has prospects in “Needs Activity”): `lastInNeedsActivity`, `daysPastNeedsActivity`, `needsActivityComplianceBad` (true when daysPastNeedsActivity ≥ 14). Territory page treats `needsActivityComplianceBad` as Stale for shelf-life status.

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `opportunityId` | gtmo_transforms SFDC opp model | customer360 opp entity | Available |
| `opportunityName` | gtmo_transforms | customer360 opp entity | Available |
| `accountId` / `accountName` | gtmo_transforms joins | customer360 joins | Available with mapping |
| `stage` | gtmo_transforms | customer360 | Available |
| `amount` | gtmo_transforms ARR fields | customer360 opportunity amount | Available |
| `daysInCurrentStage` | gtmo_transforms (`CurrentStageDurationDays`) | derived in customer360 | Available in data lake |
| `currentStageLastReached` | gtmo_transforms | customer360 stage history | Available in data lake |
| `status` | derived in endpoint | derived in UI | Derivable |
| `lastInNeedsActivity` / `daysPastNeedsActivity` / `needsActivityComplianceBad` | gtmo_transforms `sfdc_key_prospect_append_fields` (join by AccountId + owner; max ProspectLastInNeedsActivity where ProspectStatus = “Needs Activity”) | — | Available in data lake |

---

## Contract 4 — Inbound MQLs & Signals

### Endpoint
`GET /api/account360/territory-mqls-signals?owner_email={email}&window_days=30`

### Response contract
```json
{
  "windowDays": 30,
  "mqlCount": 50,
  "signalCount": 120,
  "rows": [
    {
      "prospectId": "003xxxxxxxxxxxx",
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Autodesk",
      "contactOrLeadName": "Jane Doe",
      "role": "Sr. API Developer",
      "signalDate": "2026-02-20",
      "signalType": "mql",
      "signalSummary": "MQL: Downloaded migration playbook",
      "productTags": ["KGateway", "Ambient Mesh"],
      "source": "sfdc_key_prospect_append_fields",
      "score": null,
      "prospectStatus": "Needs Activity",
      "prospectLastInNeedsActivity": "2026-02-01",
      "prospectLastOutOfNeedsActivity": null,
      "daysPastNeedsActivity": 20
    }
  ],
  "missingFields": ["score (not in BQ table today)"]
}
```

**Source:** BQ **sfdc_key_prospect_append_fields** (person-level), scoped by ProspectOwnedById. Prospects in Hivemind/Account360 = this table. Future work: see MQL doc §10.

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `mqlCount` / `signalCount` | BQ sfdc_key_prospect_append_fields | — | Available |
| `rows[].prospectId` | BQ ProspectId | — | Available |
| `rows[].contactOrLeadName`, `role`, `accountId/Name` | BQ prospect table | — | Available |
| `rows[].signalType` (mql/activity) | BQ ProspectMQLDate vs ProspectLastActivityDate | — | Available |
| `rows[].signalSummary` | BQ ProspectNavHistory, MQLAction, MQLCampaign | — | Available |
| `rows[].productTags` | BQ ProspectProductOfInterest, ProspectInferedInterest | — | Available |
| `rows[].score` | — | — | Null today; future implementation |

---

## Contract 5 — AI Suggested Actions

### Endpoint
`GET /api/account360/territory-suggested-actions?owner_email={email}`

### Response contract
```json
{
  "rows": [
    {
      "actionId": "act-123",
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Autodesk",
      "priority": "high",
      "actionType": "reengage_stale_opportunity",
      "actionText": "Follow up on Gateway Entry (42d in Discovery).",
      "reasonCodes": ["stale_stage", "high_pipeline"],
      "dueDate": "2026-02-23"
    }
  ],
  "counts": {
    "high": 6,
    "medium": 8,
    "low": 3
  }
}
```

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `priority` | derived rules in endpoint | UI-derived | Derivable |
| `actionType` | derived rules / AI | N/A | Not implemented |
| `actionText` | derived rules / AI | N/A | Derivable |
| `reasonCodes` | derived rules | N/A | Derivable |
| `dueDate` | tasks/calendar integration | implied SLA | Partial |

### Notes
- No current structured action endpoint exists.
- Fastest path: rule-based from shelf-life + inactivity + upcoming meetings.

---

## Contract 6 — Upcoming Meetings

### Endpoint
`GET /api/account360/territory-upcoming-meetings?owner_email={email}&days=7`

### Response contract
```json
{
  "windowDays": 7,
  "rows": [
    {
      "meetingId": "evt-123",
      "subject": "KGateway POC Kickoff",
      "activityDate": "2026-02-24T17:00:00Z",
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Autodesk",
      "meetingType": "poc_kickoff",
      "internalAttendees": ["sarah@solo.io"],
      "externalAttendees": ["platform@autodesk.com"],
      "prepNotes": "Review topology and risk log"
    }
  ]
}
```

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `meetingId` | customer360 activities/calendar | tasks | Partial |
| `subject` | customer360 activities | tasks title | Available |
| `activityDate` | customer360 activities | task due date | Partial |
| `meetingType` | gtmo_transforms activities enrichment | inferred from title | Partial |
| attendees fields | customer360 activity metadata | N/A | Partial |

### Notes
- Prototype parity wants calendar-event quality, not task-title heuristics.
- **Implemented:** Customer360 `GET /api/account360/territory-upcoming-meetings` (tasks DB, meeting-like title filter, owner-scoped). Returns `windowDays`, `rows[]` with meetingId, subject, activityDate, accountId, accountName, meetingType, prepNotes. Territory page uses this when owner is set; fallback to client-side task filtering when empty or unavailable.

---

## Contract 7 — Activity Gaps & Stale Accounts

### Endpoint
`GET /api/account360/territory-activity-gaps?owner_email={email}`

### Response contract
```json
{
  "rows": [
    {
      "accountId": "001xxxxxxxxxxxx",
      "accountName": "Autodesk",
      "daysSinceLastActivity": 28,
      "daysSinceLastMeeting": 42,
      "pipelineValue": 1200000,
      "fireScore": 79,
      "qualifiedRecency": "cooling",
      "stale": true
    }
  ],
  "thresholds": {
    "staleActivityDays": 14,
    "highRiskDays": 30
  }
}
```

### Field source map

| Field | Primary | Fallback | Availability |
|---|---|---|---|
| `daysSinceLastActivity` | gtmo_transforms activity context | customer360 rollup query | Partial/Derivable |
| `daysSinceLastMeeting` | gtmo_transforms activities | customer360 meetings filter | Partial/Derivable |
| `pipelineValue` | contract 2 | account rollup | Available with contract 2 |
| `fireScore` | account360 accounts payload | derived from labels | Available |
| `qualifiedRecency` | gtmo_transforms recency model | N/A | Available in data lake |
| `stale` | derived business rule | N/A | Derivable |

### Notes
- **Implemented:** Customer360 `GET /api/account360/territory-activity-gaps`. Handler fetches owner-scoped accounts from hivemind `/api/accounts` and pipeline from `/api/account360/territory-accounts-pipeline`, derives days since last activity; **stale = days_since_last_activity >= 14** (simple threshold). The composite/median staleness model applies to **Opportunity Shelf Life** (Contract 3), not to Activity Gaps. Territory page uses endpoint when owner is set; fallback to client-side derivation from account list.

---

## Customer360 vs Hivemind vs gtmo_transforms (practical guidance)

### Use Customer360 when:
- You need authenticated app-facing APIs immediately.
- The entity/activities/tasks data already exists in app DB sync paths.

### Use hivemind_web when:
- You need Account360-specific owner-scoped endpoints already proxied (`territory-kpis`, account feed).
- You want to keep logic close to current Account360 bridge behavior.

### Use gtmo_transforms when (recommended for these panels):
- You need derived analytics (stage aging, recency, signal density, campaign influence).
- You need consistent, reusable metric definitions across tools.
- You need to avoid re-deriving in frontend/customer360.

Given your existing investment, the cleanest architecture is:
1. derive in `gtmo_transforms`,
2. expose through hivemind_web account360 territory endpoints,
3. consume via customer360 proxy.

---

## Proposed implementation sequence

1. Add `pipelineByAccount` endpoint (Contract 2) from gtmo_transforms-backed source.
2. Add `territory-opportunity-shelf-life` endpoint (Contract 3) using stage duration fields.
3. Add `territory-upcoming-meetings` endpoint (Contract 6) from activities/calendar.
4. Add `territory-activity-gaps` endpoint (Contract 7) from recency models.
5. Add `territory-mqls-signals` endpoint (Contract 4).
6. Add structured `territory-suggested-actions` endpoint (Contract 5).

Once these are live, the Territory UI can be fully deterministic and prototype-accurate without fallback heuristics.

