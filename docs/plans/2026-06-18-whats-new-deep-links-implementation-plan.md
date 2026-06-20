# What's New Exact Interaction Deep Links Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Make each homepage churn signal open its exact source interaction and position the user at the quoted evidence.

**Architecture:** Preserve source navigation metadata in the digest response, then map that metadata to the account modal deep-link contract already implemented by `useModalDeepLink`. Add quote positioning to transcript activity logs so the same `highlightText` parameter works for email and activity-log transcripts.

**Tech Stack:** Go 1.25, sqlc row types, React 19, TypeScript, React Router, TanStack Query, Vitest, Testing Library.

---

### Task 1: Serialize churn source navigation metadata

**Files:**
- Modify: `internal/api/digest_types.go`
- Modify: `internal/api/digest_handlers.go`
- Test: `internal/api/digest_handlers_test.go`

**Step 1: Write the failing backend test**

Extend `TestHandleGetDigest_HappyPath` with source metadata on the churn row:

```go
SourceType:     "gong_call",
SourceRecordID: digestUUID(11),
StartMs:        pgtype.Int8{Int64: 42000, Valid: true},
```

Assert the churn signal contains:

```go
if churn.SourceType != "gong_call" { ... }
if churn.SourceRecordID != uuidToString(digestUUID(11)) { ... }
if churn.HighlightTimeMs == nil || *churn.HighlightTimeMs != 42000 { ... }
```

**Step 2: Run the focused test and verify RED**

Run:

```bash
go test ./internal/api -run TestHandleGetDigest_HappyPath
```

Expected: compilation fails because the digest fields do not exist.

**Step 3: Add the minimal response fields**

Add optional JSON fields to `DigestSignal`:

```go
SourceType      string `json:"sourceType,omitempty"`
SourceRecordID  string `json:"sourceRecordId,omitempty"`
HighlightTimeMs *int64 `json:"highlightTimeMs,omitempty"`
```

When mapping a churn row, copy `SourceType`, copy a valid
`SourceRecordID`, and allocate `HighlightTimeMs` only when `StartMs.Valid`.

**Step 4: Run the focused backend test and verify GREEN**

Run:

```bash
go test ./internal/api -run TestHandleGetDigest_HappyPath
```

Expected: PASS.

### Task 2: Generate exact homepage modal deep links

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/components/home/AccountSignalGroup.tsx`
- Test: `web/src/components/home/AccountSignalGroup.test.tsx`

**Step 1: Write failing navigation tests**

Add optional fields to test fixtures only after the tests demonstrate the
expected URLs:

```ts
sourceType: "gong_call",
sourceRecordId: "gong-record-1",
highlightTimeMs: 42000,
```

Assert clicking the churn signal navigates to:

```text
/accounts/c1/overview?modal=call&itemId=i1&highlightTimeMs=42000
```

Add equivalent tests for:

```text
gmail_email  -> modal=email, itemId=interaction ID, highlightText=evidence
activity_log -> modal=logged, itemId=source record ID, highlightText=evidence;
                fall back to the Sentiment tab if source record ID is missing
calendar_event -> modal=meeting, itemId=interaction ID
unknown -> /accounts/{companyId}/sentiment
```

Use `URLSearchParams` in assertions or exact encoded URLs so quote characters
and whitespace are verified safely.

**Step 2: Run the component test and verify RED**

Run:

```bash
cd web && npm run test:run -- src/components/home/AccountSignalGroup.test.tsx
```

Expected: churn signals still navigate to the generic Sentiment tab.

**Step 3: Add the digest TypeScript fields and route builder**

Extend `DigestSignal`:

```ts
sourceType?: string;
sourceRecordId?: string;
highlightTimeMs?: number;
```

Build query parameters with `URLSearchParams`. Preserve current support-ticket
and escalation behavior. Known interaction sources navigate to the Overview tab
with their exact modal parameters.

**Step 4: Run the component test and verify GREEN**

Run:

```bash
cd web && npm run test:run -- src/components/home/AccountSignalGroup.test.tsx
```

Expected: PASS.

### Task 3: Position transcript activity logs at quoted evidence

**Files:**
- Modify: `web/src/components/account/TranscriptActivityLogModal.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Modify: `web/src/components/account/tabs/SentimentTab.tsx`
- Create: `web/src/components/account/TranscriptActivityLogModal.test.tsx`

**Step 1: Write the failing transcript modal test**

Render a transcript log with two segments and:

```tsx
<TranscriptActivityLogModal
  log={log}
  open
  onOpenChange={vi.fn()}
  highlightText="the quoted renewal concern"
/>
```

Stub `HTMLElement.prototype.scrollIntoView`. Assert:

- the transcript is expanded without clicking “Show Transcript”;
- the matching segment has the highlighted border/ring classes;
- `scrollIntoView` is called for the matching segment.

**Step 2: Run the modal test and verify RED**

Run:

```bash
cd web && npm run test:run -- src/components/account/TranscriptActivityLogModal.test.tsx
```

Expected: TypeScript or assertion failure because the modal does not accept or
use `highlightText`.

**Step 3: Implement minimal quote matching and scrolling**

Add `highlightText?: string` to the modal props. Match normalized lowercase
quote text against the concatenated sentence text for each non-empty transcript
segment. Initialize and update `showTranscript` when a highlight is present.
After the transcript is rendered, find
`transcript-activity-segment-{index}` and call:

```ts
element.scrollIntoView({ behavior: "smooth", block: "center" });
```

Pass `highlightedTranscriptSegmentIndex` and a unique
`transcriptSegmentIdPrefix` into `ConversationSections`.

Pass `highlightText ?? undefined` from both `OverviewTab` and `SentimentTab`.
Also pass the existing deep-link `highlightTimeMs` from `OverviewTab` to
`GongCallModal`.

**Step 4: Run the modal test and verify GREEN**

Run:

```bash
cd web && npm run test:run -- src/components/account/TranscriptActivityLogModal.test.tsx
```

Expected: PASS.

### Task 4: Run focused regression tests

**Files:**
- Test: `internal/api/digest_handlers_test.go`
- Test: `web/src/components/home/AccountSignalGroup.test.tsx`
- Test: `web/src/components/account/TranscriptActivityLogModal.test.tsx`
- Test: `web/src/components/account/tabs/OverviewTab.test.tsx`

**Step 1: Run affected backend tests**

```bash
go test ./internal/api
```

Expected: PASS.

**Step 2: Run affected frontend tests**

```bash
cd web && npm run test:run -- \
  src/components/home/AccountSignalGroup.test.tsx \
  src/components/account/TranscriptActivityLogModal.test.tsx \
  src/components/account/tabs/OverviewTab.test.tsx
```

Expected: PASS.

### Task 5: Run repository verification

**Step 1: Run backend tests, lint, and build**

```bash
go test ./...
golangci-lint run
make build
```

Expected: all commands succeed.

**Step 2: Run frontend tests, lint, and build**

```bash
cd web
npm run test:run
npm run lint
npm run build
```

Expected: all commands succeed.

No commit is included in this plan because repository instructions require
explicit user authorization before committing.
