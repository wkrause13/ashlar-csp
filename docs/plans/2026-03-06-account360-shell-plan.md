# Account360 Shell Alignment Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Refactor `/account360` account and territory pages onto a shared shell/sidebar structure, remove duplicated rail presentation code, and normalize the territory filter controls without changing page behavior.

**Architecture:** Introduce shared Account360 shell/sidebar presentation components under `web/src/components/account360/`, keep page-specific data fetching and row details inside each page, and migrate both routes to the shared shell via TDD. Styling changes are limited to shell-level parity with the main app layout and the existing improved select treatment.

**Tech Stack:** React 19, TypeScript, React Router, TanStack Query, Vitest, Testing Library.

---

## Task 1: Add a shared shell/sidebar test

**Files:**
- Create: `web/src/components/account360/Account360Shell.test.tsx`
- Modify: `web/src/components/account360/Account360Shell.tsx` (later)

**Step 1: Write the failing test**

Cover:
- shared shell renders branded sidebar header
- shared shell applies the shell styling classes used by the main layout
- page content renders in the main region

**Step 2: Run test to verify it fails**

Run: `cd web && npm run test:run -- src/components/account360/Account360Shell.test.tsx`

Expected: FAIL because the shared shell component does not exist yet.

**Step 3: Write minimal implementation**

Create a reusable shell component that accepts sidebar and main content slots.

**Step 4: Run test to verify it passes**

Run: `cd web && npm run test:run -- src/components/account360/Account360Shell.test.tsx`

Expected: PASS.

## Task 2: Extract shared sidebar primitives

**Files:**
- Create: `web/src/components/account360/Account360PageSidebar.tsx`
- Modify: `web/src/pages/account360-account.tsx`
- Modify: `web/src/pages/account360-territory.tsx`

**Step 1: Write failing integration assertions**

Extend the shell test or add a page-level test that expects:
- account and territory pages render through the shared shell container
- territory filter selects use the shared styled select wrapper classes

**Step 2: Run test to verify it fails**

Run the targeted Vitest command for the new assertions.

Expected: FAIL because the pages still inline their own shell markup.

**Step 3: Write minimal implementation**

Extract the shared sidebar presentation primitives and migrate both pages to use them while preserving existing page-specific rows and actions.

**Step 4: Run test to verify it passes**

Run the targeted Vitest command again.

Expected: PASS.

## Task 3: Remove duplicated page shell markup

**Files:**
- Modify: `web/src/pages/account360-account.tsx`
- Modify: `web/src/pages/account360-territory.tsx`

**Step 1: Refactor to shared shell**

Move shared shell/header/search/filter/action layout into the new components and keep only page-specific rendering in each page.

**Step 2: Run targeted tests**

Run:
- `cd web && npm run test:run -- src/components/account360/Account360Shell.test.tsx`

Expected: PASS.

## Task 4: Full verification

**Files:**
- No code changes expected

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

Per repo instructions, stop after verification and report results without creating a commit.
