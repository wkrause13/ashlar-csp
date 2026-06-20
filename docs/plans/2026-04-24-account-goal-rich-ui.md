# Account Goal Rich UI Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Give CSMs visible and editable UI affordances for structured account goal content and attribution rationale.

**Architecture:** Extend the existing account overview goal surfaces instead of adding a new page. `CreateGoalModal` captures structured goal fields, `GoalItem` renders those fields and linked attribution metadata, and `GoalLinkControl` sends `goalAttributions` when a user saves links with rationale.

**Tech Stack:** React 19, TypeScript, Vite, TanStack Query, existing Radix/shadcn UI primitives, Vitest.

---

### Task 1: Goal Creation Fields

**Files:**
- Modify: `web/src/components/account/CreateGoalModal.tsx`
- Test: `web/src/components/account/CreateGoalModal.test.tsx`

**Steps:**
1. Write a failing test that opens the modal, fills `goalStatement`, `whyThisMatters`, `evidenceSummary`, `successIndicators`, and `evidenceStrength`, and asserts `api.createGoal` receives those fields.
2. Run `npm run test:run -- src/components/account/CreateGoalModal.test.tsx` and confirm it fails because fields are missing.
3. Add the fields to `CreateGoalModal`, using textarea inputs for longer text, a compact indicator textarea split by newline, and a select for evidence strength.
4. Rerun the test and confirm it passes.

### Task 2: Goal Detail Display

**Files:**
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Test: `web/src/components/account/tabs/OverviewTab.test.tsx`

**Steps:**
1. Write a failing test that renders a goal with structured fields and an attributed activity, expands the goal, and expects the structured evidence plus activity rationale to be visible.
2. Run `npm run test:run -- src/components/account/tabs/OverviewTab.test.tsx` and confirm it fails because the fields are not rendered.
3. Render compact sections for goal statement, why it matters, evidence summary, success indicators, evidence strength, and linked activity rationale.
4. Rerun the test and confirm it passes.

### Task 3: Goal Link Attribution Entry

**Files:**
- Modify: `web/src/components/account/GoalLinkControl.tsx`
- Test: `web/src/components/account/GoalLinkControl.test.tsx`

**Steps:**
1. Write a failing test that selects a goal, enters rationale, chooses evidence strength, saves, and expects `replaceGoalActivityLinks` to receive `goalAttributions`.
2. Run `npm run test:run -- src/components/account/GoalLinkControl.test.tsx` and confirm it fails because rationale controls are missing.
3. Add per-selected-goal rationale textarea and evidence strength select in the popover, while preserving old goal ID behavior for no rationale.
4. Rerun the test and confirm it passes.

### Task 4: Verification

Run:
- `cd web && npm run test:run -- src/components/account/CreateGoalModal.test.tsx src/components/account/GoalLinkControl.test.tsx src/components/account/tabs/OverviewTab.test.tsx`
- `cd web && npm run build`
- `cd web && npm run lint`
