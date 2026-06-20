# Bulk Email / Mail Merge

## Overview

Add outbound bulk email capability to Customer360 via the Gmail API. Users send personalized emails to groups of end users from the data explorer. Each recipient receives an individual email (mail merge style) — no recipient sees other targets. Emails are sent as the authenticated user via Gmail API `users.messages.send`.

## User Flow

1. User opens the data explorer with an `end_users` view (saved or ad-hoc filtered).
2. User selects specific rows or clicks "Email All" for the entire filtered result set.
3. A compose dialog opens with:
   - **Recipients panel** — Pre-filled from selection. User can paste additional emails (comma/newline separated) or type manually. Shows count with scrollable preview. Duplicate detection. Per-recipient remove action.
   - **Subject line** — Text input with "Insert Field" dropdown for merge variables.
   - **Body editor** — WYSIWYG Markdown editor (Tiptap or MDXEditor) with toolbar and "Insert Field" dropdown. Stores Markdown.
   - **Preview tab** — Renders the email with a real recipient's data. Navigate between recipients to verify personalization.
   - **Footer** — Recipient count, daily quota remaining, Send button with confirmation prompt.
4. Each email sent as an individual Gmail API call.
5. Progress indicator during send, summary of successes/failures on completion, retry option for failures.

## Data Model

### New Tables

**`bulk_email_campaigns`**

| Column | Type | Description |
|--------|------|-------------|
| id | UUID | Primary key |
| user_id | UUID | Sender (FK to users) |
| subject_template | TEXT | Subject with merge field placeholders |
| body_template | TEXT | Body in Markdown with merge field placeholders |
| view_id | UUID | Optional reference to the source saved view |
| status | TEXT | `draft`, `sending`, `completed`, `partial` |
| total_recipients | INT | Total count at time of send |
| success_count | INT | Successful sends |
| failure_count | INT | Failed sends |
| created_at | TIMESTAMPTZ | |
| updated_at | TIMESTAMPTZ | |

**`bulk_email_recipients`**

| Column | Type | Description |
|--------|------|-------------|
| id | UUID | Primary key |
| campaign_id | UUID | FK to bulk_email_campaigns |
| end_user_id | UUID | FK to end_users (nullable for manually added emails) |
| email_address | TEXT | Recipient email |
| status | TEXT | `pending`, `sent`, `failed`, `bounced` |
| error_message | TEXT | Error details if failed/bounced |
| gmail_message_id | TEXT | Gmail API message ID on success |
| sent_at | TIMESTAMPTZ | |

**`bulk_email_settings`**

| Column | Type | Description |
|--------|------|-------------|
| id | UUID | Primary key |
| daily_send_limit | INT | Max emails per day (admin-configured) |
| daily_send_count | INT | Current day's send count |
| count_reset_at | TIMESTAMPTZ | When the counter was last reset |
| updated_at | TIMESTAMPTZ | |

### Interaction Integration

- One `interaction` record created per campaign with type `bulk_email`.
- The campaign ID is stored on the interaction for reference.
- Template content lives on the campaign record, not duplicated per recipient.
- Company activity timelines show "Bulk email: [subject]" once per campaign, expandable to see details.
- Per-recipient tracking via `bulk_email_recipients` links to end users and their companies.

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/bulk-email/campaigns` | Create and send a campaign |
| GET | `/api/bulk-email/campaigns` | List campaigns with summary stats |
| GET | `/api/bulk-email/campaigns/{id}` | Campaign detail with recipient statuses |
| POST | `/api/bulk-email/campaigns/{id}/retry` | Retry failed recipients |
| GET | `/api/bulk-email/bounces` | List bounced recipients for cleanup |
| POST | `/api/bulk-email/bounces/{id}/dismiss` | Mark bounce as handled |
| GET | `/api/bulk-email/settings` | Get rate limit config and usage |
| PUT | `/api/bulk-email/settings` | Update rate limit (admin only) |

All endpoints require authentication. Settings endpoints require admin role.

OpenAPI spec must be updated with all new endpoints.

## Sending Flow (Backend)

1. API receives campaign request, validates daily rate limit headroom (`current_count + batch_size <= limit`).
2. Creates `bulk_email_campaigns` record with status `sending`.
3. For each recipient:
   - Renders subject and body templates with recipient's field values.
   - Converts Markdown body to HTML using goldmark.
   - Constructs MIME email with HTML and plain text parts.
   - Calls Gmail API `users.messages.send` as the authenticated user.
   - Records result in `bulk_email_recipients` (message ID on success, error on failure).
4. Updates campaign with final counts. Status set to `completed` (all success) or `partial` (some failures).
5. Creates one `interaction` record linked to the campaign.
6. Increments `daily_send_count` in `bulk_email_settings`.

## Merge Fields

### Available Fields

**End user fields:**
- `{{first_name}}`, `{{last_name}}`, `{{full_name}}`
- `{{email}}`
- `{{title}}`

**Company fields (via association):**
- `{{company_name}}`

### Resolution Rules

- Empty/null fields resolve to empty string (no leftover `{{brackets}}`).
- Preview tab highlights fields that are empty for a given recipient.
- Manually added emails (no matching end user) get no personalization — merge fields resolve to empty. Recipients panel flags these with a "No profile data" indicator.

### Template Rendering

Simple `strings.Replacer` or `text/template` in Go. Scan for `{{field_name}}` patterns, substitute from end user and associated company records.

## Frontend Components

### BulkEmailButton

- Appears in data explorer toolbar when entity type is `end_users`.
- Two modes: "Email Selected" (rows checked) and "Email All" (entire filtered view).
- Disabled with tooltip when no recipients available.

### BulkEmailDialog

Modal compose dialog:
- **Recipients section** — Pre-filled list, paste area, manual entry, duplicate detection, remove per recipient.
- **Subject input** — Text field with "Insert Field" dropdown.
- **Body editor** — Tiptap or MDXEditor with WYSIWYG toolbar + "Insert Field" dropdown. Outputs Markdown.
- **Merge field picker** — Dropdown listing available fields. Inserts at cursor in the focused field.
- **Preview tab** — Toggle between edit/preview. Shows rendered email with a real recipient's data. Navigate between recipients.
- **Footer** — Recipient count, daily quota remaining, Send button with confirmation.

### BulkEmailStatusDialog

- Progress bar during send.
- Live success/failure count.
- On completion: summary with failed recipients listed.
- "Retry Failed" button.

### BouncedContactsPage

- Table: name, email, bounce reason, originating campaign, date.
- Actions: edit contact email, dismiss bounce, remove contact.
- Accessible from admin navigation.

### BulkEmailSettingsSection

- Added to existing admin settings page.
- Daily send limit input.
- Current usage bar (sent today / limit).

## Bounce Handling

- Background job periodically checks Gmail for bounce-back / NDR messages.
- Matches bounces to sent campaigns via subject/headers and gmail message IDs.
- Updates `bulk_email_recipients` status to `bounced` with reason.
- Bounced contacts surfaced in the BouncedContactsPage for data cleanup.

## Rate Limiting

- Admin configures daily send limit via `PUT /api/bulk-email/settings`.
- Before each campaign send, API validates: `daily_send_count + batch_size <= daily_send_limit`.
- If exceeded, send is rejected with a message showing remaining quota.
- Counter resets daily, tracked by `count_reset_at` timestamp.
- Frontend shows remaining quota in the compose dialog footer.

## Security Considerations

- All sends authenticated via the user's Gmail OAuth token.
- Rate limiting prevents accidental mass sends.
- Admin-only access to settings.
- Audit logging for campaign creation and sends.
- No BCC/CC — each email is a standalone send, recipients isolated by design.
