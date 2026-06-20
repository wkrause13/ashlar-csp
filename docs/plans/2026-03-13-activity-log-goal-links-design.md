# Activity Log Goal Links Design

## Overview

Extend manual account activity logs so a CSM can associate each logged activity with one or more account goals. Linked activity stays visible in the main account feed and also appears under the relevant goal cards in the account overview.

## Goals

- Let manual activity-log entries link to multiple goals for the same account.
- Keep linked activity visible in the main activity feed without changing existing feed behavior.
- Surface linked activity under each goal in the account overview alongside linked tasks.
- Allow users to add, change, and clear linked goals when creating or editing manual activity logs.

## Non-Goals

- Linking synced or imported activity records to goals.
- Moving activity out of the main timeline when it is goal-linked.
- Adding AI-specific goal linking behavior for activity logs in this change.

## Approach

### Data model

Use the generic goal activity link table introduced for this PR:

- `goal_activity_links(goal_id uuid, company_id uuid, source_type text, source_record_id uuid, conversation_key text, created_at timestamptz)`

Manual activity logs are stored with `source_type = 'activity_log'` and `source_record_id = activity_logs.id`. This preserves correct many-to-many semantics while sharing the same table used for synced activity surfaces.

### Validation rules

- Only manual activity logs are linkable.
- Every linked goal must belong to the same `company_id` as the activity log.
- Activity creation and update should treat the submitted goal ids as the full desired set for that log entry.
- Empty goal selections should clear all existing links for that activity log.

### API shape

Manual activity-log responses should expose linked goal ids and lightweight goal summaries so the frontend can render and edit them without extra fetches.

Goal detail responses should also expose linked activity-log summaries. The goal response already groups linked tasks; this change adds a parallel linked-activity section without altering feed endpoints.

### UI behavior

`LogActivityModal` and `LoggedActivityModal` should offer a multi-select goal control sourced from the account’s goals:

- enabled only when the log is tied to a single account with available goals
- supports selecting multiple goals
- supports clearing all linked goals

The account overview goal cards should render linked manual activity in a separate subsection from linked tasks. Activity remains visible in the normal activity feed, so the goal card is additive context rather than an alternate location.

## Testing

- Backend tests for create/update validation, same-account enforcement, multi-goal persistence, and goal response shaping.
- Frontend tests for selecting and clearing multiple goals in both activity modals.
- Overview tests for rendering linked activity beneath goals while preserving existing task rendering.

## Risks

- Activity-log handlers and goal handlers already shape nested response objects, so the main risk is expanding those response payloads without regressing existing consumers.
- The join-table write path needs to avoid silently accepting cross-account goal ids, because that would create misleading goal timelines.

## Notes

- Do not commit as part of this work unless explicitly requested.
