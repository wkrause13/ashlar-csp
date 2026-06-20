# Account360 Tabs Alignment Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Make `/account360/accounts/:id` tabs match the standard account page’s tab-strip styling and route-driven interaction model while keeping the existing Account360-specific tabs.

**Architecture:** Extract a route-driven `Account360Tabs` component that mirrors the standard `AccountTabs` styling and navigation behavior, update the router to accept an optional Account360 tab segment, and remove local tab state from `Account360AccountPage` in favor of the route param.

**Tech Stack:** React 19, TypeScript, React Router, Radix Tabs, Vitest, Testing Library.

---

### Task 1: Add a failing Account360 tabs test

**Files:**
- Create: `web/src/components/account360/Account360Tabs.test.tsx`
- Create: `web/src/components/account360/Account360Tabs.tsx` (later)

**Step 1: Write the failing test**

Cover:
- active tab is read from `/account360/accounts/:id/:tab`
- clicking a different tab updates the location
- the wrapper and tab list use the standard account tab-strip classes
- a company-dependent tab is disabled when `hasCompany` is false

**Step 2: Run test to verify it fails**

Run: `cd web && npm run test:run -- src/components/account360/Account360Tabs.test.tsx`

Expected: FAIL because the component does not exist yet.

**Step 3: Write minimal implementation**

Create a route-driven `Account360Tabs` component using `useParams`, `useNavigate`, and the standard tab-strip classes.

**Step 4: Run test to verify it passes**

Run: `cd web && npm run test:run -- src/components/account360/Account360Tabs.test.tsx`

Expected: PASS.

### Task 2: Wire the route-driven tabs into Account360

**Files:**
- Modify: `web/src/App.tsx`
- Modify: `web/src/pages/account360-account.tsx`

**Step 1: Update the Account360 route**

Change the route to accept an optional tab segment:
- `account360/accounts/:id/:tab?`

**Step 2: Remove local tab state**

In `Account360AccountPage`:
- derive the active tab from the route param
- default to `overview` when the param is missing
- render the new `Account360Tabs` component
- keep the existing Account360 tab content mapped to the route-driven value

**Step 3: Run targeted tests**

Run: `cd web && npm run test:run -- src/components/account360/Account360Tabs.test.tsx`

Expected: PASS.

### Task 3: Full verification

**Files:**
- No additional code changes expected

**Step 1: Frontend verification**

Run:
- `cd web && npm run test:run`
- `cd web && npm run lint`
- `cd web && npm run build`

**Step 2: Required repo verification from AGENTS.md**

Run:
- `go test ./...`
- `golangci-lint run`
- `make build`

**Step 3: Do not commit**

Per repo rules, stop after verification and report results without creating a commit.
