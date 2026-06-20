# Archive Contacts — Design

**Date:** 2026-04-20
**Status:** Approved, ready for implementation

## Problem

On the account details page's People tab, users need a way to mark a contact
as no longer at the company. Today they have to open Salesforce and update
two custom fields by hand. This should be a one-click action in Customer360
that writes through to Salesforce.

## Salesforce behavior

Archiving a contact sets these custom fields on the Salesforce `Contact`
record:

- `Lead_Status__c` = `"Invalid"`
- `Disposition__c` = `"No longer at company"`

The action is one-way from the Customer360 UI. Reverting must be done in
Salesforce.

## UX

- Each row in the "All Contacts" table on the People tab gets a kebab (⋮)
  dropdown in the existing Actions column, replacing the standalone external-
  link icon.
- Menu items:
  - **Open details** — navigates to `/contacts/:id` (existing behavior).
  - **Archive contact…** — destructive styling, hidden when the contact is
    already archived.
- Selecting "Archive contact…" opens an `AlertDialog`:
  - Title: *"Archive {firstName} {lastName}?"*
  - Description: *"This will set their Lead Status to 'Invalid' and
    Disposition to 'No longer at company' in Salesforce. This action cannot
    be undone from Customer360."*
  - Actions: **Cancel** / **Archive** (destructive).
- After a successful archive the row stays visible with an "Archived" badge
  next to the contact's name. The dropdown no longer offers Archive for that
  row.

A contact is considered "archived" in the UI when:

```
leadStatus === "Invalid" && disposition === "No longer at company"
```

No schema change is needed — the existing `lead_status` and `disposition`
columns on `end_users` are reused.

## Data flow

```
UI dropdown → confirm dialog → POST /contacts/:id/archive
  ↓
Backend handler
  1. Load end_user by id (GetEndUserByID).
  2. Guard: source must be "salesforce" and source_id non-empty.
  3. Guard: if already archived, return 204 (idempotent).
  4. salesforce.Client.UpdateRecord(ctx, "Contact", sourceID, {
       Lead_Status__c: "Invalid",
       Disposition__c: "No longer at company",
     })
  5. On SF success: ArchiveEndUser (local UPDATE).
  6. Emit audit log entry "contact.archive".
  7. Return 204 No Content.
  ↓
UI: queryClient.invalidateQueries(["company-contacts", companyId])
    → refetch surfaces the new leadStatus/disposition → Archived badge
       renders, Archive menu item disappears.
```

On Salesforce failure the handler returns `502` and does **not** touch the
local DB, so Customer360 and Salesforce stay consistent.

## Backend changes

### New sqlc query (`db/queries/end_users.sql`)

```sql
-- name: ArchiveEndUser :exec
UPDATE end_users
SET lead_status = 'Invalid',
    disposition = 'No longer at company',
    updated_at = NOW()
WHERE id = $1;
```

Run `make sqlc` after adding.

### Response type extension (`internal/api/contact_handlers.go`)

Add two fields to `ContactWithActivityResponse`:

```go
LeadStatus  *string `json:"leadStatus"`
Disposition *string `json:"disposition"`
```

Populate them from `c.LeadStatus` / `c.Disposition` inside the existing
loop in `handleGetCompanyContacts`. The underlying query
`ListEndUsersByCompanyWithActivityCounts` already selects `e.*`, so no
query change is needed.

### New handler

`POST /contacts/{id}/archive` — `handleArchiveContact` in
`contact_handlers.go`, registered in `server.go`.

Behavior:

1. Parse the UUID; 400 on bad input.
2. `GetEndUserByID`; 404 if not found.
3. If `source != "salesforce"` or `source_id` is empty, return
   `400 "contact is not a salesforce record"`.
4. If already archived, return `204` (idempotent).
5. Call `salesforce.Client.UpdateRecord(ctx, "Contact", sourceID, fields)`.
   On error, return `502 "failed to update salesforce: {err}"`.
6. Call `ArchiveEndUser(ctx, id)`.
7. Emit `audit.Log` with action `contact.archive`.
8. Return `204`.

### Salesforce client wiring

Check whether the API `Server` already has a Salesforce client injected.
If not, add a `WithSalesforceClient(cli *salesforce.Client) ServerOption`
following the existing option pattern and wire it in `cmd/api`.

## Frontend changes

### Types (`web/src/api/types.ts`)

```ts
export interface ContactWithActivity {
  // ...existing fields
  leadStatus: string | null
  disposition: string | null
}
```

### API client (`web/src/api/client.ts`)

```ts
archiveContact: (id: string) =>
  fetchJson<void>(`${API_BASE}/contacts/${id}/archive`, { method: "POST" })
```

### `PeopleTab.tsx`

- Add `isArchived(contact)` helper.
- Replace the single `ExternalLink` icon button in `ContactRow` with a
  `DropdownMenu` (Radix) triggered by a `MoreHorizontal` icon button.
- Add an "Archived" `Badge` next to the contact name when archived.
- Add `useMutation` for `api.archiveContact` invalidating the
  `["company-contacts", company.id]` query on success. No optimistic cache
  write — the refetch carries the updated `leadStatus` / `disposition`.
- Use `AlertDialog` for the confirmation step.

If `components/ui/dropdown-menu.tsx` isn't present, add it using the same
shadcn pattern used by other Radix primitives in this repo.

## Testing

Go handler tests (`internal/api/contact_handlers_test.go`):

- Non-Salesforce contact → 400, no SF call, no DB change.
- Already archived → 204, no SF call, no DB change.
- Salesforce error → 502, local row unchanged.
- Happy path → 204, SF called with the right fields, local row updated.

Frontend: exercise the dropdown + confirmation flow manually in the dev
server and confirm the Archived badge appears after success.

## YAGNI / explicitly out of scope

- Un-archive / reversal from the UI.
- Bulk archive.
- A separate "archived" column or dedicated archived-contacts view.
- A "View in Salesforce" menu item (not requested).
