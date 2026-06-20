# Account360 Tabs Alignment Design

## Overview

Align the `/account360/accounts/:id` tab strip with the standard `/accounts/:id/overview` interaction pattern without replacing the Account360-specific tab model. The Account360 page should keep its existing tabs and content, but the tab strip should look and behave like the standard account page: horizontally scrollable, text-first, and route-driven instead of local-state driven.

## Goals

- Preserve the existing Account360 tab destinations and content areas.
- Make Account360 tab selection URL-driven so tab clicks update the route.
- Match the standard account page tab-strip styling and interaction pattern.
- Keep existing direct links to `/account360/accounts/:id` working by defaulting that route to the overview tab state.

## Non-Goals

- Replace the Account360 tab set with the standard account detail tab set.
- Convert the whole Account360 account page into nested outlet-based routes.
- Rewrite the underlying tab content panels.

## Approach

### Shared Account360 tab component

Extract the Account360 tab strip into a dedicated `Account360Tabs` component under `web/src/components/account360/`.

That component will:

- use the current route params to determine the active tab
- navigate on tab clicks using the account id in the URL
- reuse the same wrapper and `TabsList` / `TabsTrigger` styling used by the standard account tabs

### Route model

Update the Account360 route to accept an optional tab segment:

- `/account360/accounts/:id/:tab?`

This keeps existing links to `/account360/accounts/:id` working while allowing tab clicks to navigate to explicit tab paths such as `/account360/accounts/:id/hivemind`.

### Tab state

Remove local `activeTab` state from `Account360AccountPage`.

Instead:

- derive the active tab from the route param
- default to `overview` when the route omits the tab segment
- pass the route-derived value into `Tabs`

### Visual alignment

Use the same tab strip treatment as `AccountTabs`:

- horizontal scroll container
- `TabsList` with compact pill styling
- text-first labels
- no icon-led tab emphasis

Company-gated tabs can remain disabled when no company data is available.

## Testing

- Add a frontend test for the extracted Account360 tabs component.
- Verify:
  - the active tab is derived from the URL
  - clicking a tab updates the location
  - the shared standard-style tab-strip classes are present
  - disabled company-dependent tabs remain non-navigable when company data is missing

## Risks

- The Account360 page is currently a single large component, so the change should stop at tab-strip extraction and route-driven state.
- Optional route segments are a pragmatic fit here, but they are not a full nested-route conversion. That is intentional to keep churn low.

## Notes

- Do not commit as part of this work unless explicitly requested.
