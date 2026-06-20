# Archive Contacts Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Let users archive a contact from the account People tab, which writes `Lead_Status__c="Invalid"` and `Disposition__c="No longer at company"` to Salesforce and persists those values locally so the row renders with an "Archived" badge.

**Architecture:** New `POST /api/contacts/{id}/archive` handler on the existing Go API server. Handler looks up the contact, calls `salesforce.SalesforceClient.UpdateRecord` (already implemented), then updates the local `end_users` row via a new sqlc `ArchiveEndUser` query. Frontend replaces the single external-link icon in `ContactRow` with a `DropdownMenu` that offers "Open details" and "Archive contact…", gated by an `AlertDialog` confirmation. On success, we invalidate the contacts query; the refetched row exposes `leadStatus` / `disposition` so the archived badge renders and the Archive menu item hides.

**Tech Stack:** Go 1.25 + sqlc + pgx, existing `salesforce.SalesforceClient` interface, React 19 + TanStack Query v5, Radix UI DropdownMenu / AlertDialog primitives (already present in `components/ui/`).

**Design reference:** `docs/plans/2026-04-20-archive-contacts-design.md`.

**Pre-existing hooks (verified, do not re-discover):**
- `internal/api/server.go:74` already holds `sfClient salesforce.SalesforceClient`, injected via `WithSalesforceClient` (`server.go:149`). No wiring change.
- `internal/salesforce/client.go:376` implements `UpdateRecord(ctx, sobject, id, fields)`; the interface at `client.go:19` exposes it.
- `internal/api/contact_handlers.go` already defines `ContactWithActivityResponse` at line 587 and populates it in `handleGetCompanyContacts` (line 622). The underlying sqlc query `ListEndUsersByCompanyWithActivityCounts` already selects `e.*`, so no query change is required to expose `lead_status` / `disposition`.
- `internal/db/models.go:480` — `EndUser` has `Source string`, `SourceID string`, `LeadStatus pgtype.Text`, `Disposition pgtype.Text`.
- Tests: `internal/api/field_mappings_test.go:20-70` shows the mock pattern. Mocks embed `db.Querier` / `salesforce.SalesforceClient` and override specific methods with `*Fn` fields. Use `NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))`.
- `internal/api/contact_handlers.go:196` shows the `auditLogger.LogAsync` pattern — copy it.
- UI primitives: `web/src/components/ui/dropdown-menu.tsx` and `web/src/components/ui/alert-dialog.tsx` already exist.

**Working directory for every command below:** `/Users/wkrause/development/customer360/.worktrees/archive-contacts` (branch `feature/archive-contacts`).

---

## Task 1: Add `ArchiveEndUser` sqlc query

**Files:**
- Modify: `db/queries/end_users.sql`

**Step 1: Append the query**

Append to the bottom of `db/queries/end_users.sql`:

```sql
-- name: ArchiveEndUser :exec
UPDATE end_users
SET lead_status = 'Invalid',
    disposition = 'No longer at company',
    updated_at = NOW()
WHERE id = $1;
```

**Step 2: Regenerate sqlc code**

Run (from the worktree root): `make sqlc`

Expected: command exits 0; `internal/db/end_users.sql.go` now contains an `ArchiveEndUser(ctx, id) error` method on `Queries`.

**Step 3: Sanity-compile**

Run: `go build ./...`

Expected: no output, exit 0.

**Step 4: Commit**

```bash
git add db/queries/end_users.sql internal/db/end_users.sql.go
git commit -m "feat(db): add ArchiveEndUser query for contact archiving"
```

---

## Task 2: Expose `leadStatus` / `disposition` in the contacts list response

**Files:**
- Modify: `internal/api/contact_handlers.go` (struct at line 587, loop at line 669)

**Step 1: Add fields to `ContactWithActivityResponse`**

Edit the struct (currently ends at line 604). Add these two fields immediately before `CustomFields`:

```go
LeadStatus  *string `json:"leadStatus"`
Disposition *string `json:"disposition"`
```

**Step 2: Populate them in the conversion loop**

In `handleGetCompanyContacts` (the loop starting at line 668), add the two fields to the literal:

```go
LeadStatus:  textToPtr(c.LeadStatus),
Disposition: textToPtr(c.Disposition),
```

(`textToPtr` is already used in this file for nullable text columns.)

**Step 3: Compile**

Run: `go build ./...`
Expected: no output, exit 0.

**Step 4: Run existing API tests to confirm nothing broke**

Run: `go test ./internal/api -run TestFieldMappingHandlers -count=1`
Expected: PASS.

**Step 5: Commit**

```bash
git add internal/api/contact_handlers.go
git commit -m "feat(api): surface leadStatus and disposition in contact list"
```

---

## Task 3: Write the failing archive-handler test

**Files:**
- Create: `internal/api/archive_contact_test.go`

This task ONLY creates the test. It must compile and fail (the handler doesn't exist yet).

**Step 1: Write the test file**

Create `internal/api/archive_contact_test.go` with this exact content:

```go
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

// --- Mocks ---

type archiveMockQuerier struct {
	db.Querier
	GetEndUserByIDFn func(ctx context.Context, id pgtype.UUID) (db.EndUser, error)
	ArchiveEndUserFn func(ctx context.Context, id pgtype.UUID) error
}

func (m *archiveMockQuerier) GetEndUserByID(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
	return m.GetEndUserByIDFn(ctx, id)
}

func (m *archiveMockQuerier) ArchiveEndUser(ctx context.Context, id pgtype.UUID) error {
	return m.ArchiveEndUserFn(ctx, id)
}

func (m *archiveMockQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	return db.AuditLog{}, nil
}

type archiveFakeSFClient struct {
	salesforce.SalesforceClient
	UpdateRecordFn func(ctx context.Context, sobject, id string, fields map[string]interface{}) error
	calls          []map[string]interface{}
}

func (f *archiveFakeSFClient) UpdateRecord(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
	f.calls = append(f.calls, fields)
	return f.UpdateRecordFn(ctx, sobject, id, fields)
}

// --- Helpers ---

func archiveTestUUID() pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{0xab, 0xcd}, Valid: true}
}

func archiveTestContact(source string, leadStatus, disposition pgtype.Text) db.EndUser {
	return db.EndUser{
		ID:          archiveTestUUID(),
		Source:      source,
		SourceID:    "003XXXXXXXXXXXXXXX",
		LeadStatus:  leadStatus,
		Disposition: disposition,
	}
}

func archiveDoRequest(t *testing.T, server *Server, idStr string) *httptest.ResponseRecorder {
	t.Helper()
	user := &auth.User{Email: "u@example.com", Name: "U"}
	req := httptest.NewRequest("POST", "/api/contacts/"+idStr+"/archive", nil)
	req.SetPathValue("id", idStr)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	w := httptest.NewRecorder()
	server.handleArchiveContact(w, req)
	return w
}

// --- Tests ---

func TestHandleArchiveContact(t *testing.T) {
	// Shared test id in the canonical UUID form for the pgtype.UUID above.
	idStr := "abcd0000-0000-0000-0000-000000000000"

	t.Run("happy path: writes to salesforce then updates local row", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				assert.Equal(t, "Contact", sobject)
				assert.Equal(t, "003XXXXXXXXXXXXXXX", id)
				assert.Equal(t, "Invalid", fields["Lead_Status__c"])
				assert.Equal(t, "No longer at company", fields["Disposition__c"])
				return nil
			},
		}
		archiveCalled := false
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				archiveCalled = true
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)

		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.True(t, archiveCalled, "local ArchiveEndUser should be called on SF success")
		assert.Len(t, sf.calls, 1, "salesforce should be called exactly once")
	})

	t.Run("already archived: short-circuits with 204 and no SF call", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				t.Fatalf("salesforce must not be called when contact is already archived")
				return nil
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce",
					pgtype.Text{String: "Invalid", Valid: true},
					pgtype.Text{String: "No longer at company", Valid: true},
				), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called when already archived")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusNoContent, w.Code)
	})

	t.Run("non-salesforce contact: 400 and no side effects", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				t.Fatalf("salesforce must not be called for a non-salesforce contact")
				return nil
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("manual", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("salesforce failure: 502 and local row unchanged", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				return errors.New("sf boom")
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called when SF write fails")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusBadGateway, w.Code)

		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		assert.Contains(t, body["error"], "salesforce")
	})

	t.Run("invalid UUID: 400", func(t *testing.T) {
		server := NewServer(nil, slog.Default(), WithQueries(&archiveMockQuerier{}), WithSalesforceClient(&archiveFakeSFClient{}))
		w := archiveDoRequest(t, server, "not-a-uuid")
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}
```

**Step 2: Run the test to confirm it fails as expected**

Run: `go test ./internal/api -run TestHandleArchiveContact -count=1`

Expected: **compile error** — `server.handleArchiveContact undefined`. This is the red step; proceed to Task 4 to make it green.

**Step 3: Do NOT commit yet.** The test lives alongside the handler commit in Task 4.

---

## Task 4: Implement `handleArchiveContact`

**Files:**
- Modify: `internal/api/contact_handlers.go` (add handler after `handleUpdateEndUser`)
- Modify: `internal/api/server.go` (register route)

**Step 1: Add the handler**

Append this to `internal/api/contact_handlers.go` (place it after `handleUpdateEndUser`, before `handleGetContactActivities`):

```go
// handleArchiveContact archives a contact by writing invalid lead status to Salesforce.
//
//	@Summary		Archive contact
//	@Description	Marks a Salesforce-sourced contact as archived. Sets Lead_Status__c to "Invalid" and Disposition__c to "No longer at company" in Salesforce, then mirrors the change locally. Idempotent: a 204 is returned if the contact is already archived.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Param			id	path	string	true	"Contact ID (UUID)"
//	@Success		204
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid ID or non-Salesforce contact"
//	@Failure		404	{object}	docs.ErrorResponse	"Contact not found"
//	@Failure		502	{object}	docs.ErrorResponse	"Salesforce update failed"
//	@Router			/contacts/{id}/archive [post]
func (s *Server) handleArchiveContact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	endUser, err := s.queries.GetEndUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	if endUser.Source != "salesforce" || endUser.SourceID == "" {
		s.errorResponse(w, http.StatusBadRequest, "contact is not a salesforce record")
		return
	}

	// Idempotency: if already archived, return success without touching SF or DB.
	if endUser.LeadStatus.Valid && endUser.LeadStatus.String == "Invalid" &&
		endUser.Disposition.Valid && endUser.Disposition.String == "No longer at company" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if s.sfClient == nil {
		s.errorResponse(w, http.StatusBadGateway, "salesforce client not configured")
		return
	}

	fields := map[string]interface{}{
		"Lead_Status__c": "Invalid",
		"Disposition__c": "No longer at company",
	}
	if err := s.sfClient.UpdateRecord(ctx, "Contact", endUser.SourceID, fields); err != nil {
		s.logger.Error("failed to archive contact in salesforce", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusBadGateway, "failed to update salesforce: "+err.Error())
		return
	}

	if err := s.queries.ArchiveEndUser(ctx, id); err != nil {
		s.logger.Error("salesforce updated but local archive failed", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "salesforce updated but local archive failed")
		return
	}

	if user := getUserFromContext(ctx); user != nil {
		name := ""
		if endUser.FirstName.Valid {
			name = endUser.FirstName.String
		}
		if endUser.LastName.Valid {
			if name != "" {
				name += " "
			}
			name += endUser.LastName.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "contact",
			ResourceID:   idStr,
			ResourceName: name,
			Details:      map[string]interface{}{"archived": true},
			Request:      r,
		})
	}

	w.WriteHeader(http.StatusNoContent)
}
```

**Step 2: Register the route**

In `internal/api/server.go`, find the block registering contact routes (around line 679-681) and add the new route directly under the existing ones:

```go
s.mux.HandleFunc("POST /api/contacts/{id}/archive", s.handleArchiveContact)
```

**Step 3: Run the tests**

Run: `go test ./internal/api -run TestHandleArchiveContact -count=1 -v`

Expected: all five subtests PASS.

**Step 4: Run the full API test suite to confirm no regressions**

Run: `go test ./internal/api -count=1`

Expected: PASS.

**Step 5: Commit**

```bash
git add internal/api/contact_handlers.go internal/api/server.go internal/api/archive_contact_test.go
git commit -m "feat(api): add POST /contacts/:id/archive handler"
```

---

## Task 5: Frontend — extend `ContactWithActivity` type and add API client method

**Files:**
- Modify: `web/src/api/types.ts` (interface at line 581)
- Modify: `web/src/api/client.ts`

**Step 1: Add two fields to the type**

In `web/src/api/types.ts`, inside `ContactWithActivity` (line 581), add these two fields immediately after `totalActivityCount`:

```ts
  leadStatus: string | null
  disposition: string | null
```

**Step 2: Add the API client method**

In `web/src/api/client.ts`, find `getCompanyContacts` (around line 835). Add the new method immediately after the `getCompanyContacts` block:

```ts
archiveContact: (id: string) =>
  fetchJson<void>(`${API_BASE}/contacts/${id}/archive`, { method: "POST" }),
```

(Match the surrounding style — trailing comma, 2-space indent.)

**Step 3: Type-check**

Run: `cd web && npm run build` (or `npx tsc --noEmit` if available — check `package.json` scripts first).

Expected: build succeeds with no TS errors.

**Step 4: Commit**

```bash
git add web/src/api/types.ts web/src/api/client.ts
git commit -m "feat(web): add archiveContact api client and response fields"
```

---

## Task 6: Frontend — add archive UI to `ContactRow`

**Files:**
- Modify: `web/src/components/account/tabs/PeopleTab.tsx`

This task updates only the `ContactRow` function (currently lines 522-616) and its imports.

**Step 1: Update imports**

At the top of the file:

- Add `MoreHorizontal` to the `lucide-react` import block (line 39-54).
- Add a new import block for `DropdownMenu` primitives:

  ```tsx
  import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
  } from "@/components/ui/dropdown-menu";
  import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
  } from "@/components/ui/alert-dialog";
  ```

  (Verify the exported names match `web/src/components/ui/dropdown-menu.tsx` and `alert-dialog.tsx` — they follow shadcn conventions.)

**Step 2: Add the `isArchived` helper above `ContactRow`**

Just above the existing `function ContactRow(...)` (around line 522), add:

```tsx
function isArchived(c: ContactWithActivity): boolean {
  return c.leadStatus === "Invalid" && c.disposition === "No longer at company";
}
```

**Step 3: Replace the `ContactRow` body**

Replace the entire `ContactRow` function (lines 522-616) with this implementation:

```tsx
function ContactRow({ contact }: { contact: ContactWithActivity }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { company } = useAccountContext();
  const [confirmOpen, setConfirmOpen] = useState(false);

  const archiveMutation = useMutation({
    mutationFn: () => api.archiveContact(contact.id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-contacts", company.id] });
      setConfirmOpen(false);
    },
  });

  const archived = isArchived(contact);

  const handleRowClick = () => {
    navigate(`/contacts/${contact.id}`);
  };

  return (
    <>
      <TableRow className="cursor-pointer hover:bg-muted/50" onClick={handleRowClick}>
        <TableCell>
          <div className="flex items-center gap-3">
            <div className="h-8 w-8 rounded-full bg-muted flex items-center justify-center">
              <span className="text-xs font-medium">
                {contact.firstName?.charAt(0)}
                {contact.lastName?.charAt(0)}
              </span>
            </div>
            <div>
              <div className="flex items-center gap-2">
                <span className="font-medium">
                  {contact.firstName} {contact.lastName}
                </span>
                {contact.isPrimary && (
                  <Star className="h-3.5 w-3.5 text-primary fill-primary" />
                )}
                {archived && (
                  <Badge variant="secondary" className="text-xs">
                    Archived
                  </Badge>
                )}
              </div>
            </div>
          </div>
        </TableCell>
        <TableCell className="text-muted-foreground">
          {contact.title || "-"}
        </TableCell>
        <TableCell>
          {contact.email ? (
            <a
              href={`mailto:${contact.email}`}
              className="text-sm text-primary hover:underline"
              onClick={(e) => e.stopPropagation()}
            >
              {contact.email}
            </a>
          ) : (
            "-"
          )}
        </TableCell>
        <TableCell>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex items-center gap-2">
                  <div className="flex items-center gap-1">
                    <Activity className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-sm font-medium">{contact.totalActivityCount}</span>
                  </div>
                </div>
              </TooltipTrigger>
              <TooltipContent>
                <div className="text-xs space-y-1">
                  <div className="flex items-center gap-2">
                    <PhoneCall className="h-3 w-3" />
                    <span>{contact.gongCallCount} calls</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Mail className="h-3 w-3" />
                    <span>{contact.emailCount} emails</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Calendar className="h-3 w-3" />
                    <span>{contact.calendarEventCount} meetings</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Ticket className="h-3 w-3" />
                    <span>{contact.zendeskTicketCount} tickets</span>
                  </div>
                </div>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </TableCell>
        <TableCell onClick={(e) => e.stopPropagation()}>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="h-8 w-8">
                <MoreHorizontal className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => navigate(`/contacts/${contact.id}`)}>
                Open details
              </DropdownMenuItem>
              {!archived && (
                <DropdownMenuItem
                  className="text-destructive focus:text-destructive"
                  onSelect={(e) => {
                    e.preventDefault();
                    setConfirmOpen(true);
                  }}
                >
                  Archive contact…
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </TableCell>
      </TableRow>

      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Archive {contact.firstName} {contact.lastName}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              This will set their Lead Status to &ldquo;Invalid&rdquo; and Disposition
              to &ldquo;No longer at company&rdquo; in Salesforce. This action
              cannot be undone from Customer360.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={archiveMutation.isPending}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault();
                archiveMutation.mutate();
              }}
              disabled={archiveMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {archiveMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                "Archive"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
```

**Step 4: Remove `ExternalLink` from imports if unused**

After the replacement above, `ExternalLink` is no longer referenced in this file. Remove it from the `lucide-react` import block.

**Step 5: Type-check and build**

Run: `cd web && npm run build`
Expected: success, zero TS errors.

**Step 6: Manual smoke test (golden path)**

```bash
# Terminal 1
make db-up && make migrate-up
./bin/api serve

# Terminal 2
cd web && npm run dev
```

Open `http://localhost:5174`, navigate to any account's People tab:

1. Confirm each contact row shows a kebab (⋮) icon instead of the external-link icon.
2. Click the kebab → you should see "Open details" and "Archive contact…".
3. Click "Open details" → navigates to `/contacts/:id`.
4. Click "Archive contact…" → confirmation dialog appears with correct name + copy.
5. Click Cancel → dialog closes, nothing changes.
6. For a Salesforce-sourced test contact, click Archive → dialog shows a spinner, closes on success; the row now shows an "Archived" badge next to the name and the dropdown no longer offers Archive.
7. Open the row's contact in Salesforce directly and verify `Lead_Status__c=Invalid`, `Disposition__c="No longer at company"`.

If you can't exercise step 7 (no SF access in dev), say so explicitly in the final report rather than claiming success.

**Step 7: Commit**

```bash
git add web/src/components/account/tabs/PeopleTab.tsx
git commit -m "feat(web): add archive action to contacts table on people tab"
```

---

## Task 7: Final verification pass

**Step 1: Full backend test sweep**

Run: `go test ./... -count=1`
Expected: all packages PASS.

**Step 2: Frontend build**

Run: `cd web && npm run build`
Expected: clean build.

**Step 3: Lint (if configured)**

Run: `cd web && npm run lint` (skip if script absent).

**Step 4: Summary commit (if any tidy-ups emerged)**

Only if you made small follow-up fixes during verification, commit them now with a clear message. Otherwise skip.

---

## What is explicitly out of scope

- Un-archive / reversal from the UI.
- Bulk archive.
- New `is_archived` column or archived-only view.
- "View in Salesforce" menu item.
- Changes to the sync engine (sync remains receive-only here).
