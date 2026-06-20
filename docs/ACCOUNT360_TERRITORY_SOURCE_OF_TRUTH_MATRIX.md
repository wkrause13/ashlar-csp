# Account360 Territory Source-of-Truth Matrix

This defines how Customer360 and Hivemind should be combined in Territory so both systems are used intentionally.

## Panel/Data Ownership

- `Active Pipeline`, `Pipeline Forecast by Stage`
  - Primary: Hivemind (`hivemind_dev.sfdc_key_opportunity_append_fields`)
  - Enrichment: Customer360 account profile fields when available
  - Notes: Use weighted adjusted probability + expected ARR from Hivemind.

- `Pipeline & Stale Risk by Account` (merged panel)
  - Primary: Hivemind opp metrics (pipeline/probability)
  - Enrichment: Customer360 activity/task context and account metadata
  - Notes: Risk/status logic should be derived from opp stage-aging and shown inline.

- `MQLs & Signals` blended stream
  - Primary: Hivemind for MQL/signal timeline
  - Primary (parallel): Customer360 for Gmail/calendar/meeting activity
  - Merge: Single reverse-chronological stream with source labels.

- `Needs Activity`
  - Primary: Hivemind prospect status/trend data
  - Enrichment: Customer360 account activity freshness and tasks
  - Notes: prioritize by expected ARR at risk where possible.

- `Actions Due`
  - Primary: Customer360 tasks/meetings
  - Enrichment: Hivemind risk/probability to rank urgency
  - Notes: action queue should be "scan and do."

## Scope Rules

- `Exclude customers` must apply to all visible Territory panels and calculations.
- Scope should be based on the same territory account ID/name set used in the left rail.

## Linking Rules (Customer360)

- Resolve with `source=salesforce` and Salesforce `source_id` (15/18 compatible lookup).
- Account sync must include all account types (not only `Type='Customer'`) for full territory coverage.
- Customer app surfaces should stay customer-only by default; Account360 uses dedicated linking/activity endpoints for broader coverage.

## Display Rules

- Keep source labels visible (`Customer360`, `Hivemind`) on blended outputs.
- Hide low-information event text by default (`activity`, placeholders); allow audit toggle to reveal.
- Favor concise action-oriented summaries; expose dense details progressively.
