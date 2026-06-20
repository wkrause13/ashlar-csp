# Account Goal Durable Model Design

**Date:** 2026-04-24

## Overview

Extend the existing account goals feature so goals and activity attributions can persist the structured intent needed by account-planning agents and CSM workflows. The first slice focuses on durable data and API shape, not on end-to-end autonomous goal generation.

The current feature already supports account-scoped goals, task linkage, and activity linkage across activity logs, Gmail threads, calendar events, Gong calls, and Zendesk tickets. The gap is that goal rationale, evidence, success indicators, and per-activity attribution rationale are either absent or must be packed into unstructured descriptions.

## Goals

- Store outcome-oriented goal details separately from a short display title.
- Store why a goal matters, evidence summary, suggested success indicators, and evidence strength.
- Store a rationale and evidence strength for each goal/activity attribution.
- Preserve existing goal CRUD and activity-link behavior for current UI callers.
- Keep the model simple enough for CSM UI and future agent tools to share.

## Non-Goals

- Build the full autonomous goal-generation workflow.
- Integrate the CSM Learning Hub into the agent prompt.
- Replace existing task goal links.
- Normalize evidence into multiple citation tables.
- Add scoring or automatic goal status derivation.

## Recommended Approach

Extend the existing tables:

- Add structured nullable text fields and JSON success indicators to `account_goals`.
- Add attribution rationale fields to `goal_activity_links`.
- Keep current endpoints and payloads backward-compatible.
- Allow a richer goal attribution request shape alongside the current `goalIds` array.

This avoids a new subsystem while giving the future agent workflow durable places to write its output.

## Data Model

### `account_goals`

Add:

| Column | Type | Notes |
|--------|------|-------|
| `goal_statement` | text | Outcome-oriented statement. Falls back to `description` or title in older records. |
| `why_this_matters` | text | Business, customer, or CS rationale. |
| `evidence_summary` | text | Concise account-specific evidence. |
| `success_indicators` | jsonb | Array of strings, default `[]`. |
| `evidence_strength` | text | `low`, `medium`, or `high`; default `medium`. |

### `goal_activity_links`

Add:

| Column | Type | Notes |
|--------|------|-------|
| `rationale` | text | Why the activity supports, informs, or relates to the goal. |
| `evidence_strength` | text | `low`, `medium`, or `high`; default `medium`. |
| `created_by_user_id` | uuid | Optional user attribution. |
| `updated_at` | timestamptz | Updated whenever the attribution changes. |

## API Shape

Goal responses include the new goal fields:

```json
{
  "id": "uuid",
  "title": "Move platform team to production",
  "goalStatement": "Enable the platform team to run Gloo Gateway in production for the initial ingress modernization use case.",
  "whyThisMatters": "Production adoption is the strongest retention and value proof for this account.",
  "evidenceSummary": "Architecture doc and recent meetings point to production readiness as the active customer outcome.",
  "successIndicators": [
    "Production environment identified",
    "Blockers tracked to owner",
    "Customer confirms production cutover"
  ],
  "evidenceStrength": "high"
}
```

Goal activity attribution writes support the existing shape:

```json
{
  "sourceType": "gong_call",
  "sourceRecordId": "uuid",
  "goalIds": ["uuid"]
}
```

They also support the new richer shape:

```json
{
  "sourceType": "gong_call",
  "sourceRecordId": "uuid",
  "goalAttributions": [
    {
      "goalId": "uuid",
      "rationale": "Customer discussed production-readiness blockers tied to this goal.",
      "evidenceStrength": "high"
    }
  ]
}
```

When both `goalIds` and `goalAttributions` are provided, the richer attribution array should be authoritative.

## Validation

- `evidence_strength` must be one of `low`, `medium`, or `high`.
- `success_indicators` must be a JSON array of strings at the API boundary.
- All attributed goals must belong to the target company.
- Existing activity target validation remains unchanged.
- Empty `goalIds` or `goalAttributions` clears the target’s current links.

## Testing

- Backend tests for creating, listing, getting, and updating goals with structured fields.
- Backend tests for rejecting invalid evidence strength.
- Backend tests for replacing activity goal links with rationales.
- Backward compatibility tests for existing `goalIds` request shape.
- TypeScript API type updates for frontend callers.

## Rollout

This is additive and backward-compatible. Existing rows receive defaults, existing callers can keep sending `goalIds`, and existing UI can render the new fields incrementally.
