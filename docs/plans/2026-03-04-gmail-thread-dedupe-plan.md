# Gmail Thread Dedupe Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Hide near-identical duplicate Gmail messages in thread view while preserving canonical latest message and raw stored data.

**Architecture:** Add dedupe logic in the Gmail thread API handler after fetching thread rows and before converting to `ActivityResponse`. Compute a deterministic fingerprint from normalized sender/recipients/subject/body, then collapse messages with the same fingerprint that occur within a bounded time window. Keep the most recent message from each duplicate cluster and preserve chronological output order.

**Tech Stack:** Go, net/http handlers, sqlc-generated query rows, existing API test harness.

---

### Task 1: Add failing tests for thread dedupe behavior

**Files:**
- Create: `internal/api/google_handlers_test.go`

**Step 1: Write failing tests**
- Add test that sets up three same-thread messages with identical content close in time and expects a single response message.
- Add test that ensures same-content messages outside the dedupe window are not collapsed.

**Step 2: Run tests to verify RED**
- Run: `go test ./internal/api -run TestHandleGetGmailThread -v`
- Expected: fail because handler currently returns all rows.

### Task 2: Implement dedupe in Gmail thread handler

**Files:**
- Modify: `internal/api/google_handlers.go`

**Step 1: Add minimal implementation**
- Introduce helper(s) to normalize email message fields and build a dedupe fingerprint.
- Deduplicate by: same fingerprint and timestamps within a 2-hour window.
- Keep most recent message in each duplicate cluster.
- Keep sorted ascending by `received_at` in output.

**Step 2: Run tests to verify GREEN**
- Run: `go test ./internal/api -run TestHandleGetGmailThread -v`
- Expected: pass.

### Task 3: Verify repo-level quality gates for touched areas

**Files:**
- Modify (if required by lint/test feedback): `internal/api/google_handlers.go`, `internal/api/google_handlers_test.go`

**Step 1: Run required checks**
- `go test ./...`
- `golangci-lint run`
- `make build`

**Step 2: Confirm no regressions**
- Ensure dedupe tests remain passing and no handler behavior regressions are introduced for non-duplicate thread messages.
