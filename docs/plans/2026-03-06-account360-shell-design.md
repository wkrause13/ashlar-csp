# Account360 Shell Alignment Design

## Overview

Align the `/account360` account and territory pages around a shared shell/sidebar structure so they stop drifting from each other and from the broader app shell. The goal is not a full visual redesign. It is a maintainability refactor that consolidates duplicated sidebar behavior, normalizes the obviously inconsistent controls, and applies the shell styling choices that are already established elsewhere in the frontend.

## Goals

- Remove duplicated Account360 shell/sidebar markup from the two page components.
- Centralize the shared sidebar presentation in reusable Account360 components.
- Bring the Account360 shell closer to the main app shell where the current divergence is clearly accidental.
- Normalize the territory page filter controls so they match the already-improved account page treatment.
- Preserve the existing page-specific data and behavior for territory and account views.

## Non-Goals

- Rebuild the internal content panels on either page.
- Force every Account360 card and empty state onto `glass-card`.
- Rewrite the existing unused `Account360Sidebar` navigation model into the page-level account/territory rail in one step.

## Approach

### Shared shell

Create a reusable shell component for the common Account360 page frame:

- left rail container
- shell header treatment
- search/filter/action areas
- main content wrapper

This keeps both pages on the same structure while still allowing each page to supply its own rail body and main content.

### Shared sidebar sections

Extract the repeated territory/account rail pieces into small shared components:

- shell header
- search input wrapper
- filter select field styling
- grouped account list section
- sidebar footer actions
- sidebar insights sections for upcoming meetings and activity gaps

The account and territory pages can still differ in the row detail they render, but the layout, spacing, and control styling should come from the shared components.

### Styling alignment

Apply the shell-level styling changes that are clearly consistent with the main app shell:

- use `bg-card/50`
- use `border-border/50`
- use `backdrop-blur-sm`
- use the branded `C3` gradient header treatment instead of the flat `LayoutDashboard` header

Keep existing `bg-card` content cards in place for now. Those are common enough elsewhere in the codebase that treating them as a violation would be overreach.

### Select normalization

Replace the territory page’s plain native `<select>` styling with the same styled select wrapper already used on the account page. This is a contained improvement and does not require adopting the Radix `Select` component everywhere.

## Testing

- Add a frontend test for the shared Account360 shell/sidebar component behavior and styling hooks.
- Verify both pages render through the shared shell and preserve their route-specific content.
- Run the required frontend and repo-wide verification commands from `AGENTS.md`.

## Risks

- The existing unused `Account360Sidebar` component solves a different problem than the duplicated page rail, so trying to force-fit it would create more churn than value.
- The account and territory sidebars are similar but not identical. The extraction should stop at the layout/presentation seam and leave page-specific row content in each page.

## Implementation Notes

- Do not edit `internal/db/*.go`.
- Do not commit as part of this work unless explicitly requested.
