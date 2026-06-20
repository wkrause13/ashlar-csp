# Bulk Email / Mail Merge Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add outbound bulk email (mail merge) from the data explorer, sending personalized individual emails via Gmail API.

**Architecture:** New database tables for campaigns, recipients, and settings. New Go handler file for bulk email API endpoints. Gmail API `users.messages.send` for sending. Markdown-to-HTML via goldmark. Frontend compose dialog triggered from data explorer toolbar. Tiptap WYSIWYG editor for Markdown body composition.

**Tech Stack:** Go 1.25+ (backend), PostgreSQL 17, sqlc, React 19, TypeScript, TanStack Query v5, Tiptap (new dependency), goldmark (new Go dependency), Radix UI, Tailwind CSS v4.

---

## Task 1: Database Migration — New Tables

**Files:**
- Create: `db/migrations/030_bulk_email.up.sql`
- Create: `db/migrations/030_bulk_email.down.sql`

**Step 1: Write the up migration**

```sql
-- db/migrations/030_bulk_email.up.sql

-- Campaign records: one per bulk send
CREATE TABLE bulk_email_campaigns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    subject_template TEXT NOT NULL,
    body_template TEXT NOT NULL,
    view_id UUID REFERENCES views(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'sending' CHECK (status IN ('sending', 'completed', 'partial')),
    total_recipients INT NOT NULL DEFAULT 0,
    success_count INT NOT NULL DEFAULT 0,
    failure_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bulk_email_campaigns_user_id ON bulk_email_campaigns(user_id);
CREATE INDEX idx_bulk_email_campaigns_status ON bulk_email_campaigns(status);

-- Per-recipient send tracking
CREATE TABLE bulk_email_recipients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES bulk_email_campaigns(id) ON DELETE CASCADE,
    end_user_id UUID REFERENCES end_users(id) ON DELETE SET NULL,
    email_address TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'bounced')),
    error_message TEXT,
    gmail_message_id TEXT,
    sent_at TIMESTAMPTZ
);

CREATE INDEX idx_bulk_email_recipients_campaign_id ON bulk_email_recipients(campaign_id);
CREATE INDEX idx_bulk_email_recipients_end_user_id ON bulk_email_recipients(end_user_id);
CREATE INDEX idx_bulk_email_recipients_status ON bulk_email_recipients(status);

-- Org-level rate limit settings (singleton row)
CREATE TABLE bulk_email_settings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    daily_send_limit INT NOT NULL DEFAULT 500,
    daily_send_count INT NOT NULL DEFAULT 0,
    count_reset_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed a default settings row
INSERT INTO bulk_email_settings (daily_send_limit, daily_send_count) VALUES (500, 0);
```

**Step 2: Write the down migration**

```sql
-- db/migrations/030_bulk_email.down.sql
DROP TABLE IF EXISTS bulk_email_recipients;
DROP TABLE IF EXISTS bulk_email_campaigns;
DROP TABLE IF EXISTS bulk_email_settings;
```

**Step 3: Run migration**

Run: `make migrate-up`
Expected: Migration 030 applied successfully.

**Step 4: Commit**

```bash
git add db/migrations/030_bulk_email.up.sql db/migrations/030_bulk_email.down.sql
git commit -m "feat: add bulk email database tables (campaigns, recipients, settings)"
```

---

## Task 2: sqlc Queries — Bulk Email

**Files:**
- Create: `db/queries/bulk_email_campaigns.sql`
- Create: `db/queries/bulk_email_recipients.sql`
- Create: `db/queries/bulk_email_settings.sql`

**Step 1: Write campaign queries**

```sql
-- db/queries/bulk_email_campaigns.sql

-- name: CreateBulkEmailCampaign :one
INSERT INTO bulk_email_campaigns (user_id, subject_template, body_template, view_id, status, total_recipients)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetBulkEmailCampaign :one
SELECT * FROM bulk_email_campaigns WHERE id = $1;

-- name: ListBulkEmailCampaigns :many
-- List campaigns ordered by most recent, with pagination
SELECT * FROM bulk_email_campaigns
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountBulkEmailCampaigns :one
SELECT COUNT(*) FROM bulk_email_campaigns;

-- name: UpdateBulkEmailCampaignCounts :exec
UPDATE bulk_email_campaigns
SET success_count = $2, failure_count = $3, status = $4, updated_at = NOW()
WHERE id = $1;
```

**Step 2: Write recipient queries**

```sql
-- db/queries/bulk_email_recipients.sql

-- name: CreateBulkEmailRecipient :one
INSERT INTO bulk_email_recipients (campaign_id, end_user_id, email_address, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListBulkEmailRecipientsByCampaign :many
SELECT * FROM bulk_email_recipients
WHERE campaign_id = $1
ORDER BY email_address;

-- name: UpdateBulkEmailRecipientStatus :exec
UPDATE bulk_email_recipients
SET status = $2, error_message = $3, gmail_message_id = $4, sent_at = $5
WHERE id = $1;

-- name: ListFailedBulkEmailRecipients :many
-- List failed recipients for a campaign (for retry)
SELECT * FROM bulk_email_recipients
WHERE campaign_id = $1 AND status = 'failed'
ORDER BY email_address;

-- name: ListBouncedBulkEmailRecipients :many
-- List all bounced recipients across campaigns for cleanup
SELECT
    r.id, r.campaign_id, r.end_user_id, r.email_address,
    r.status, r.error_message, r.gmail_message_id, r.sent_at,
    c.subject_template AS campaign_subject,
    c.created_at AS campaign_created_at
FROM bulk_email_recipients r
JOIN bulk_email_campaigns c ON c.id = r.campaign_id
WHERE r.status = 'bounced'
ORDER BY r.sent_at DESC
LIMIT $1 OFFSET $2;

-- name: CountBouncedBulkEmailRecipients :one
SELECT COUNT(*) FROM bulk_email_recipients WHERE status = 'bounced';

-- name: UpdateBulkEmailRecipientBounced :exec
-- Mark a recipient as bounced with reason
UPDATE bulk_email_recipients
SET status = 'bounced', error_message = $2
WHERE id = $1;

-- name: DismissBulkEmailBounce :exec
-- Dismiss a bounce by setting status back to sent
UPDATE bulk_email_recipients
SET status = 'sent', error_message = NULL
WHERE id = $1 AND status = 'bounced';

-- name: ResetFailedRecipientsToRetry :exec
-- Reset failed recipients to pending for retry
UPDATE bulk_email_recipients
SET status = 'pending', error_message = NULL, gmail_message_id = NULL, sent_at = NULL
WHERE campaign_id = $1 AND status = 'failed';

-- name: ListPendingBulkEmailRecipients :many
-- List pending recipients (for sending or retry)
SELECT r.*, eu.first_name, eu.last_name, eu.title, eu.company_id
FROM bulk_email_recipients r
LEFT JOIN end_users eu ON eu.id = r.end_user_id
WHERE r.campaign_id = $1 AND r.status = 'pending'
ORDER BY r.email_address;
```

**Step 3: Write settings queries**

```sql
-- db/queries/bulk_email_settings.sql

-- name: GetBulkEmailSettings :one
-- Get the singleton settings row (creates default if none exists)
SELECT * FROM bulk_email_settings LIMIT 1;

-- name: UpdateBulkEmailSettings :one
-- Admin updates the daily send limit
UPDATE bulk_email_settings
SET daily_send_limit = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: IncrementBulkEmailDailySendCount :exec
-- Increment the daily send count by N
UPDATE bulk_email_settings
SET daily_send_count = daily_send_count + $1, updated_at = NOW();

-- name: ResetBulkEmailDailyCount :exec
-- Reset daily count (called when count_reset_at is stale)
UPDATE bulk_email_settings
SET daily_send_count = 0, count_reset_at = NOW(), updated_at = NOW();
```

**Step 4: Generate Go code**

Run: `make sqlc`
Expected: New files generated in `internal/db/` for bulk email queries.

**Step 5: Commit**

```bash
git add db/queries/bulk_email_campaigns.sql db/queries/bulk_email_recipients.sql db/queries/bulk_email_settings.sql internal/db/
git commit -m "feat: add sqlc queries for bulk email campaigns, recipients, and settings"
```

---

## Task 3: Go Dependencies — goldmark for Markdown-to-HTML

**Files:**
- Modify: `go.mod`
- Modify: `go.sum`

**Step 1: Add goldmark dependency**

Run: `cd /home/solo/development/customer360 && go get github.com/yuin/goldmark@latest`
Expected: goldmark added to go.mod.

**Step 2: Commit**

```bash
git add go.mod go.sum
git commit -m "deps: add goldmark for Markdown-to-HTML conversion"
```

---

## Task 4: Gmail API Send Method

**Files:**
- Modify: `internal/google/gmail.go`
- Modify: `internal/google/oauth.go`

**Step 1: Add gmail.send scope constant**

In `internal/google/oauth.go`, add the send scope constant after the existing scope constants (around line 22):

```go
ScopeGmailSend = "https://www.googleapis.com/auth/gmail.send"
```

This scope is NOT added to `IntegrationScopes()` — integration-level Gmail access remains read-only. The send scope will be required on the user's personal Google connection. This means the send capability will use the user's own OAuth token (personal connection), not the workspace integration token.

**Step 2: Add SendMessage method to GmailClient**

In `internal/google/gmail.go`, add a new method after the existing `GetAttachment` method. This method takes a raw RFC 2822 message (base64url-encoded) and sends it via `users.messages.send`:

```go
// SendMessage sends an email via the Gmail API.
// The raw parameter must be a base64url-encoded RFC 2822 message.
func (c *GmailClient) SendMessage(ctx context.Context, raw string) (*SentMessage, error) {
	payload := map[string]string{"raw": raw}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshaling send request: %w", err)
	}

	respBody, err := c.doRequest(ctx, "POST", "/messages/send", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	var msg SentMessage
	if err := json.Unmarshal(respBody, &msg); err != nil {
		return nil, fmt.Errorf("parsing send response: %w", err)
	}

	return &msg, nil
}
```

Also add the `SentMessage` response struct near the other struct definitions:

```go
// SentMessage is the response from sending a message via Gmail API
type SentMessage struct {
	ID       string   `json:"id"`
	ThreadID string   `json:"threadId"`
	LabelIDs []string `json:"labelIds"`
}
```

And add `"bytes"` to the imports if not already present.

**Step 3: Run tests**

Run: `go build ./internal/google/...`
Expected: Compiles without errors.

**Step 4: Commit**

```bash
git add internal/google/gmail.go internal/google/oauth.go
git commit -m "feat: add Gmail API SendMessage method and gmail.send scope"
```

---

## Task 5: Bulk Email Sending Engine

**Files:**
- Create: `internal/api/bulk_email_sender.go`

**Step 1: Write the bulk email sending engine**

This file contains the template rendering, MIME construction, and send-loop logic. It is called by the API handler but is its own file for clarity.

```go
package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/yuin/goldmark"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// MergeFields holds the field values for template rendering.
type MergeFields struct {
	FirstName   string
	LastName    string
	FullName    string
	Email       string
	Title       string
	CompanyName string
}

// renderTemplate replaces {{field_name}} placeholders with values.
func renderTemplate(tmpl string, fields MergeFields) string {
	r := strings.NewReplacer(
		"{{first_name}}", fields.FirstName,
		"{{last_name}}", fields.LastName,
		"{{full_name}}", fields.FullName,
		"{{email}}", fields.Email,
		"{{title}}", fields.Title,
		"{{company_name}}", fields.CompanyName,
	)
	return r.Replace(tmpl)
}

// markdownToHTML converts Markdown to HTML using goldmark.
func markdownToHTML(md string) (string, error) {
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(md), &buf); err != nil {
		return "", fmt.Errorf("converting markdown: %w", err)
	}
	return buf.String(), nil
}

// buildRawEmail constructs a base64url-encoded RFC 2822 MIME message
// with both text/plain (Markdown source) and text/html parts.
func buildRawEmail(from, to, subject, textBody, htmlBody string) (string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// Write top-level headers
	headers := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%s\r\n\r\n",
		mail.Address{Address: from}.String(),
		mail.Address{Address: to}.String(),
		subject,
		writer.Boundary(),
	)
	buf.Reset()
	buf.WriteString(headers)

	// text/plain part
	textHeader := textproto.MIMEHeader{}
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	pw, err := writer.CreatePart(textHeader)
	if err != nil {
		return "", fmt.Errorf("creating text part: %w", err)
	}
	if _, err := pw.Write([]byte(textBody)); err != nil {
		return "", fmt.Errorf("writing text part: %w", err)
	}

	// text/html part
	htmlHeader := textproto.MIMEHeader{}
	htmlHeader.Set("Content-Type", "text/html; charset=UTF-8")
	hw, err := writer.CreatePart(htmlHeader)
	if err != nil {
		return "", fmt.Errorf("creating html part: %w", err)
	}
	if _, err := hw.Write([]byte(htmlBody)); err != nil {
		return "", fmt.Errorf("writing html part: %w", err)
	}

	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("closing multipart writer: %w", err)
	}

	return base64.URLEncoding.EncodeToString(buf.Bytes()), nil
}

// RecipientWithData holds a pending recipient row plus resolved end user fields.
type RecipientWithData struct {
	Recipient   db.ListPendingBulkEmailRecipientsRow
	MergeFields MergeFields
}

// resolveRecipientFields builds MergeFields from the joined recipient+end_user data.
// companyNames is a map of company_id -> company name, pre-fetched.
func resolveRecipientFields(r db.ListPendingBulkEmailRecipientsRow, companyNames map[string]string) MergeFields {
	firstName := ""
	if r.FirstName.Valid {
		firstName = r.FirstName.String
	}
	lastName := ""
	if r.LastName.Valid {
		lastName = r.LastName.String
	}
	title := ""
	if r.Title.Valid {
		title = r.Title.String
	}
	companyName := ""
	if r.CompanyID.Valid {
		companyName = companyNames[uuidToString(r.CompanyID)]
	}

	fullName := strings.TrimSpace(firstName + " " + lastName)

	return MergeFields{
		FirstName:   firstName,
		LastName:    lastName,
		FullName:    fullName,
		Email:       r.EmailAddress,
		Title:       title,
		CompanyName: companyName,
	}
}

// sendCampaignEmails sends all pending recipients for a campaign.
// Returns (successCount, failureCount).
func (s *Server) sendCampaignEmails(
	ctx context.Context,
	campaign db.BulkEmailCampaign,
	gmailClient *google.GmailClient,
	senderEmail string,
) (int, int) {
	recipients, err := s.queries.ListPendingBulkEmailRecipients(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to list pending recipients", "campaign_id", campaign.ID, "error", err)
		return 0, 0
	}

	// Pre-fetch company names for all recipients
	companyNames := s.prefetchCompanyNames(ctx, recipients)

	successCount := 0
	failureCount := 0

	for _, r := range recipients {
		fields := resolveRecipientFields(r, companyNames)

		// Render templates
		subject := renderTemplate(campaign.SubjectTemplate, fields)
		bodyMD := renderTemplate(campaign.BodyTemplate, fields)

		// Convert markdown to HTML
		bodyHTML, err := markdownToHTML(bodyMD)
		if err != nil {
			s.logger.Error("markdown conversion failed", "recipient", r.EmailAddress, "error", err)
			bodyHTML = "<pre>" + bodyMD + "</pre>"
		}

		// Build MIME message
		raw, err := buildRawEmail(senderEmail, r.EmailAddress, subject, bodyMD, bodyHTML)
		if err != nil {
			s.recordSendFailure(ctx, r.ID, fmt.Sprintf("build email: %v", err))
			failureCount++
			continue
		}

		// Send via Gmail API
		sent, err := gmailClient.SendMessage(ctx, raw)
		if err != nil {
			s.recordSendFailure(ctx, r.ID, fmt.Sprintf("gmail send: %v", err))
			failureCount++
			continue
		}

		// Record success
		now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
		if err := s.queries.UpdateBulkEmailRecipientStatus(ctx, db.UpdateBulkEmailRecipientStatusParams{
			ID:             r.ID,
			Status:         "sent",
			GmailMessageID: pgtype.Text{String: sent.ID, Valid: true},
			SentAt:         now,
		}); err != nil {
			s.logger.Error("failed to update recipient status", "id", r.ID, "error", err)
		}
		successCount++
	}

	return successCount, failureCount
}

func (s *Server) recordSendFailure(ctx context.Context, recipientID pgtype.UUID, errMsg string) {
	if err := s.queries.UpdateBulkEmailRecipientStatus(ctx, db.UpdateBulkEmailRecipientStatusParams{
		ID:           recipientID,
		Status:       "failed",
		ErrorMessage: pgtype.Text{String: errMsg, Valid: true},
	}); err != nil {
		s.logger.Error("failed to record send failure", "id", recipientID, "error", err)
	}
}

func (s *Server) prefetchCompanyNames(ctx context.Context, recipients []db.ListPendingBulkEmailRecipientsRow) map[string]string {
	names := make(map[string]string)
	seen := make(map[string]bool)
	for _, r := range recipients {
		if r.CompanyID.Valid {
			id := uuidToString(r.CompanyID)
			if !seen[id] {
				seen[id] = true
				company, err := s.queries.GetCompanyByID(ctx, r.CompanyID)
				if err == nil && company.Name.Valid {
					names[id] = company.Name.String
				}
			}
		}
	}
	return names
}
```

**Step 2: Run tests**

Run: `go build ./internal/api/...`
Expected: Compiles without errors.

**Step 3: Commit**

```bash
git add internal/api/bulk_email_sender.go
git commit -m "feat: add bulk email sending engine with template rendering and MIME construction"
```

---

## Task 6: API Handlers — Bulk Email

**Files:**
- Create: `internal/api/bulk_email_handlers.go`
- Modify: `internal/api/server.go` (register routes)

**Step 1: Write the bulk email handler file**

Create `internal/api/bulk_email_handlers.go` with all handler functions. Follow the exact patterns from `view_handlers.go` — swagger annotations, request/response types, error handling, audit logging.

The file should contain:

1. **Request/Response types:**
   - `CreateBulkEmailCampaignRequest` — `subjectTemplate`, `bodyTemplate`, `recipients` (array of `{endUserId?, email}`)`, `viewId?`
   - `BulkEmailCampaignResponse` — campaign fields + recipient summary
   - `BulkEmailRecipientResponse` — recipient fields
   - `BulkEmailSettingsResponse` — settings fields + quota info
   - `UpdateBulkEmailSettingsRequest` — `dailySendLimit`
   - `BounceResponse` — bounce detail with campaign context

2. **Handlers:**
   - `handleCreateBulkEmailCampaign` — POST `/api/bulk-email/campaigns`: Validates rate limit headroom. Creates campaign + recipient rows. Gets the user's personal Google integration token. Creates `GmailClient`. Calls `sendCampaignEmails`. Updates campaign counts. Creates interaction. Returns campaign summary.
   - `handleListBulkEmailCampaigns` — GET `/api/bulk-email/campaigns`: Paginated list.
   - `handleGetBulkEmailCampaign` — GET `/api/bulk-email/campaigns/{id}`: Campaign detail with recipients.
   - `handleRetryBulkEmailCampaign` — POST `/api/bulk-email/campaigns/{id}/retry`: Resets failed recipients to pending, re-sends.
   - `handleListBulkEmailBounces` — GET `/api/bulk-email/bounces`: Paginated bounce list.
   - `handleDismissBulkEmailBounce` — POST `/api/bulk-email/bounces/{id}/dismiss`.
   - `handleGetBulkEmailSettings` — GET `/api/bulk-email/settings`: Returns settings + remaining quota.
   - `handleUpdateBulkEmailSettings` — PUT `/api/bulk-email/settings`: Admin-only update.

**Key implementation detail for `handleCreateBulkEmailCampaign`:**

The handler needs the user's personal Google OAuth access token to send emails. It should:
1. Get the current user's email from context
2. Look up their personal Google integration via `GetGoogleIntegrationByEmail`
3. Refresh the token if expired (using `s.googleIntegrationOAuthClient.RefreshAccessToken`)
4. Create a `google.NewGmailClient(accessToken)` with the refreshed token
5. Send emails using `sendCampaignEmails`

**Rate limit check logic:**
1. Call `GetBulkEmailSettings`
2. If `count_reset_at` is before today midnight, call `ResetBulkEmailDailyCount`
3. Check `daily_send_count + len(recipients) <= daily_send_limit`
4. If exceeded, return 429 with remaining quota info

**Interaction creation after send:**
1. Create one interaction per unique company_id across recipients
2. Source type: `bulk_email`, source record ID: campaign ID
3. Title: `Bulk email: <subject_template>`
4. Preview: first 200 chars of body template

**Step 2: Register routes in server.go**

In `internal/api/server.go` `registerRoutes()`, add after the existing route blocks:

```go
// Bulk email routes
s.mux.HandleFunc("POST /api/bulk-email/campaigns", s.handleCreateBulkEmailCampaign)
s.mux.HandleFunc("GET /api/bulk-email/campaigns", s.handleListBulkEmailCampaigns)
s.mux.HandleFunc("GET /api/bulk-email/campaigns/{id}", s.handleGetBulkEmailCampaign)
s.mux.HandleFunc("POST /api/bulk-email/campaigns/{id}/retry", s.handleRetryBulkEmailCampaign)
s.mux.HandleFunc("GET /api/bulk-email/bounces", s.handleListBulkEmailBounces)
s.mux.HandleFunc("POST /api/bulk-email/bounces/{id}/dismiss", s.handleDismissBulkEmailBounce)
s.mux.HandleFunc("GET /api/bulk-email/settings", s.handleGetBulkEmailSettings)
s.mux.HandleFunc("PUT /api/bulk-email/settings", s.handleUpdateBulkEmailSettings)
```

**Step 3: Run tests**

Run: `go build ./internal/api/...`
Expected: Compiles without errors.

**Step 4: Commit**

```bash
git add internal/api/bulk_email_handlers.go internal/api/server.go
git commit -m "feat: add bulk email API handlers and route registration"
```

---

## Task 7: Go Unit Tests — Bulk Email Sender

**Files:**
- Create: `internal/api/bulk_email_sender_test.go`

**Step 1: Write tests for template rendering and MIME construction**

Test the pure functions: `renderTemplate`, `markdownToHTML`, `buildRawEmail`.

```go
package api

import (
	"strings"
	"testing"
)

func TestRenderTemplate(t *testing.T) {
	tests := []struct {
		name     string
		tmpl     string
		fields   MergeFields
		expected string
	}{
		{
			name: "all fields",
			tmpl: "Hello {{first_name}} {{last_name}} at {{company_name}}",
			fields: MergeFields{
				FirstName:   "Jane",
				LastName:    "Doe",
				CompanyName: "Acme Inc",
			},
			expected: "Hello Jane Doe at Acme Inc",
		},
		{
			name:     "empty fields resolve to empty string",
			tmpl:     "Hello {{first_name}}, welcome to {{company_name}}",
			fields:   MergeFields{},
			expected: "Hello , welcome to ",
		},
		{
			name:     "no placeholders",
			tmpl:     "Hello everyone!",
			fields:   MergeFields{FirstName: "Jane"},
			expected: "Hello everyone!",
		},
		{
			name: "full name",
			tmpl: "Dear {{full_name}}",
			fields: MergeFields{
				FullName: "Jane Doe",
			},
			expected: "Dear Jane Doe",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := renderTemplate(tt.tmpl, tt.fields)
			if result != tt.expected {
				t.Errorf("renderTemplate() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestMarkdownToHTML(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		shouldMatch string // substring to check
	}{
		{
			name:        "bold text",
			input:       "Hello **world**",
			shouldMatch: "<strong>world</strong>",
		},
		{
			name:        "link",
			input:       "[click here](https://example.com)",
			shouldMatch: `<a href="https://example.com">click here</a>`,
		},
		{
			name:        "paragraph",
			input:       "Simple text",
			shouldMatch: "<p>Simple text</p>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html, err := markdownToHTML(tt.input)
			if err != nil {
				t.Fatalf("markdownToHTML() error = %v", err)
			}
			if !strings.Contains(html, tt.shouldMatch) {
				t.Errorf("markdownToHTML() = %q, should contain %q", html, tt.shouldMatch)
			}
		})
	}
}

func TestBuildRawEmail(t *testing.T) {
	raw, err := buildRawEmail("sender@example.com", "recipient@example.com", "Test Subject", "Hello plain", "<p>Hello html</p>")
	if err != nil {
		t.Fatalf("buildRawEmail() error = %v", err)
	}
	if raw == "" {
		t.Error("buildRawEmail() returned empty string")
	}
	// The result should be base64url encoded
	if strings.ContainsAny(raw, "+/") {
		t.Error("buildRawEmail() should use base64url encoding (no + or /)")
	}
}
```

**Step 2: Run tests**

Run: `go test ./internal/api/ -run TestRenderTemplate -v && go test ./internal/api/ -run TestMarkdownToHTML -v && go test ./internal/api/ -run TestBuildRawEmail -v`
Expected: All tests pass.

**Step 3: Commit**

```bash
git add internal/api/bulk_email_sender_test.go
git commit -m "test: add unit tests for bulk email template rendering and MIME construction"
```

---

## Task 8: Frontend — API Client & Types

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`

**Step 1: Add TypeScript types**

In `web/src/api/types.ts`, add at the end:

```typescript
// Bulk Email / Mail Merge
export interface BulkEmailCampaign {
  id: string;
  userId: string;
  subjectTemplate: string;
  bodyTemplate: string;
  viewId?: string;
  status: 'sending' | 'completed' | 'partial';
  totalRecipients: number;
  successCount: number;
  failureCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface BulkEmailRecipient {
  id: string;
  campaignId: string;
  endUserId?: string;
  emailAddress: string;
  status: 'pending' | 'sent' | 'failed' | 'bounced';
  errorMessage?: string;
  gmailMessageId?: string;
  sentAt?: string;
}

export interface BulkEmailCampaignDetail extends BulkEmailCampaign {
  recipients: BulkEmailRecipient[];
}

export interface BulkEmailSettings {
  id: string;
  dailySendLimit: number;
  dailySendCount: number;
  countResetAt: string;
  updatedAt: string;
}

export interface BulkEmailBounce {
  id: string;
  campaignId: string;
  endUserId?: string;
  emailAddress: string;
  errorMessage?: string;
  campaignSubject: string;
  campaignCreatedAt: string;
  sentAt?: string;
}

export interface CreateBulkEmailCampaignRequest {
  subjectTemplate: string;
  bodyTemplate: string;
  recipients: Array<{ endUserId?: string; email: string }>;
  viewId?: string;
}
```

**Step 2: Add API methods**

In `web/src/api/client.ts`, add to the `api` object:

```typescript
// Bulk Email
createBulkEmailCampaign: (data: CreateBulkEmailCampaignRequest) =>
  fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns`, {
    method: "POST",
    body: JSON.stringify(data),
  }),

listBulkEmailCampaigns: (limit = 25, offset = 0) =>
  fetchJson<BulkEmailCampaign[]>(`${API_BASE}/bulk-email/campaigns?limit=${limit}&offset=${offset}`),

getBulkEmailCampaign: (id: string) =>
  fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns/${id}`),

retryBulkEmailCampaign: (id: string) =>
  fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns/${id}/retry`, {
    method: "POST",
  }),

listBulkEmailBounces: (limit = 25, offset = 0) =>
  fetchJson<BulkEmailBounce[]>(`${API_BASE}/bulk-email/bounces?limit=${limit}&offset=${offset}`),

dismissBulkEmailBounce: (id: string) =>
  fetchJson<void>(`${API_BASE}/bulk-email/bounces/${id}/dismiss`, {
    method: "POST",
  }),

getBulkEmailSettings: () =>
  fetchJson<BulkEmailSettings>(`${API_BASE}/bulk-email/settings`),

updateBulkEmailSettings: (data: { dailySendLimit: number }) =>
  fetchJson<BulkEmailSettings>(`${API_BASE}/bulk-email/settings`, {
    method: "PUT",
    body: JSON.stringify(data),
  }),
```

Add the necessary imports at the top of `types.ts` or ensure the new types are exported.

**Step 3: Commit**

```bash
git add web/src/api/types.ts web/src/api/client.ts
git commit -m "feat: add bulk email API client methods and TypeScript types"
```

---

## Task 9: Frontend — Install Tiptap

**Files:**
- Modify: `web/package.json`

**Step 1: Install Tiptap dependencies**

Run: `cd /home/solo/development/customer360/web && npm install @tiptap/react @tiptap/starter-kit @tiptap/extension-link @tiptap/extension-placeholder @tiptap/pm`
Expected: Packages added to package.json.

**Step 2: Commit**

```bash
git add web/package.json web/package-lock.json
git commit -m "deps: add Tiptap editor for bulk email WYSIWYG Markdown editing"
```

---

## Task 10: Frontend — BulkEmailButton Component

**Files:**
- Create: `web/src/components/data-table/BulkEmailButton.tsx`
- Modify: `web/src/pages/data-table.tsx`

**Step 1: Create the BulkEmailButton component**

This is a button that appears in the data explorer toolbar when viewing `end_users`. It opens the compose dialog. It receives:
- `entityType: string` — Only renders when `"end_users"`
- `selectedIds: Set<string>` — Currently selected row IDs
- `selectedRows: Record<string, unknown>[]` — The actual row data for selected items
- `totalCount: number` — Total rows in current filtered view
- `viewId?: string` — Current view ID (optional, for campaign reference)
- `filters: FilterGroup` — Current filters (to query all when "Email All")
- `columns: ColumnConfig[]` — Current columns

The button should:
- Only render when `entityType === "end_users"`
- Show "Email Selected (N)" when rows are selected, "Email All (N)" otherwise
- Use the `Mail` icon from lucide-react
- Open the BulkEmailDialog when clicked
- Be disabled with a tooltip if no recipients (0 total count)

**Step 2: Wire the button into data-table.tsx**

In `web/src/pages/data-table.tsx`, import `BulkEmailButton` and render it in the toolbar area (near the existing action buttons). Pass the required props.

**Step 3: Commit**

```bash
git add web/src/components/data-table/BulkEmailButton.tsx web/src/pages/data-table.tsx
git commit -m "feat: add BulkEmailButton to data explorer toolbar for end_users views"
```

---

## Task 11: Frontend — TiptapEditor Component

**Files:**
- Create: `web/src/components/bulk-email/TiptapEditor.tsx`

**Step 1: Create reusable Tiptap editor component**

This component wraps Tiptap with a toolbar for bold, italic, links, bulleted lists, and an "Insert Field" dropdown. It outputs Markdown via a `onChange(markdown: string)` callback.

Props:
- `content: string` — Initial Markdown content
- `onChange: (markdown: string) => void` — Called on content change
- `placeholder?: string` — Placeholder text
- `mergeFields: Array<{ label: string; value: string }>` — Available merge fields for insert dropdown

The editor should:
- Initialize from Markdown content
- Provide a toolbar with formatting buttons (Bold, Italic, Link, Bullet List)
- Include an "Insert Field" dropdown that inserts `{{field_name}}` at cursor
- Output Markdown on change (convert Tiptap HTML to Markdown, or use a Tiptap Markdown extension)
- Style consistently with the app using Tailwind classes

**Note:** For Markdown output, use `@tiptap/pm` utilities to serialize. Alternatively, store as HTML internally and convert on send — since the backend accepts Markdown, the simplest approach is to use Tiptap's HTML output and convert server-side. Update the design accordingly: the body editor stores HTML, and the backend converts HTML directly (skipping goldmark). This simplifies the frontend significantly.

**Actually, simpler approach:** Use Tiptap as a rich text editor, store the output as HTML. The backend sends both the HTML version and a plain-text version (stripped tags). This avoids the Markdown round-trip entirely and is more consistent with how Gmail works. The `body_template` column stores HTML with merge field placeholders. Goldmark is no longer needed — remove it from Task 3 if not yet implemented.

**Step 2: Commit**

```bash
git add web/src/components/bulk-email/TiptapEditor.tsx
git commit -m "feat: add TiptapEditor component with formatting toolbar and merge field insertion"
```

---

## Task 12: Frontend — BulkEmailDialog Component

**Files:**
- Create: `web/src/components/bulk-email/BulkEmailDialog.tsx`

**Step 1: Create the compose dialog**

This is the main compose experience. It's a Radix Dialog that contains:

1. **Recipients section** (top):
   - Scrollable list of pre-filled recipients (name, email, remove button)
   - Badge showing count
   - "Add recipients" area: a textarea for pasting comma/newline-separated emails
   - Manual email input with "Add" button
   - Duplicate detection (highlight duplicates, prevent adding)
   - Flag manually added emails with "No profile data" indicator

2. **Subject input** (middle):
   - Text input with "Insert Field" dropdown button at right end
   - Clicking a field inserts `{{field_name}}` at cursor

3. **Body editor** (middle):
   - TiptapEditor component from Task 11
   - Full toolbar + merge field insertion

4. **Preview tab** (toggle):
   - Toggle between "Edit" and "Preview" tabs
   - Preview renders the composed email with the first recipient's actual data
   - Left/right arrows to navigate between recipients in preview
   - Highlight empty merge fields with a subtle warning background

5. **Footer** (bottom):
   - Recipient count: "Sending to N recipients"
   - Quota display: "N / M daily quota remaining" (fetched from settings API)
   - Cancel button
   - Send button with confirmation dialog ("Send to N recipients?")

Props:
- `open: boolean`
- `onOpenChange: (open: boolean) => void`
- `recipients: Array<{ id?: string; email: string; firstName?: string; lastName?: string; title?: string; companyName?: string }>`
- `viewId?: string`
- `onSendComplete: (campaign: BulkEmailCampaignDetail) => void`

State:
- `subjectTemplate: string`
- `bodyTemplate: string` (HTML from Tiptap)
- `recipientList: Recipient[]` (mutable, starts from props)
- `previewIndex: number`
- `isSending: boolean`
- `showPreview: boolean`

On send:
- Call `api.createBulkEmailCampaign()` with the template and recipients
- Show `BulkEmailStatusDialog` with the result
- Call `onSendComplete` with the campaign detail

**Step 2: Commit**

```bash
git add web/src/components/bulk-email/BulkEmailDialog.tsx
git commit -m "feat: add BulkEmailDialog compose experience with recipients, editor, and preview"
```

---

## Task 13: Frontend — BulkEmailStatusDialog Component

**Files:**
- Create: `web/src/components/bulk-email/BulkEmailStatusDialog.tsx`

**Step 1: Create the status/results dialog**

This dialog shows after a campaign is sent. It displays:

1. **Summary card:**
   - Total sent, success count (green), failure count (red)
   - Campaign status badge (completed / partial)
   - Subject line

2. **Failed recipients list** (if any):
   - Table: email, error message
   - "Retry Failed" button that calls `api.retryBulkEmailCampaign(id)`

3. **Close button**

Props:
- `open: boolean`
- `onOpenChange: (open: boolean) => void`
- `campaign: BulkEmailCampaignDetail | null`
- `onRetry: (campaign: BulkEmailCampaignDetail) => void`

**Step 2: Commit**

```bash
git add web/src/components/bulk-email/BulkEmailStatusDialog.tsx
git commit -m "feat: add BulkEmailStatusDialog for send results and retry"
```

---

## Task 14: Frontend — Bounced Contacts Page

**Files:**
- Create: `web/src/pages/admin/bounced-contacts.tsx`
- Modify: `web/src/App.tsx` (add route)

**Step 1: Create the bounced contacts page**

This page shows a table of bounced email recipients for data cleanup. It uses:

- `useQuery` to fetch `api.listBulkEmailBounces()`
- Table columns: Contact Email, Bounce Reason, Campaign Subject, Campaign Date, Actions
- Actions column: "Dismiss" button (calls `api.dismissBulkEmailBounce(id)`)
- Empty state when no bounces

**Step 2: Add route**

In `web/src/App.tsx`, add a route:
```tsx
<Route path="admin/bounced-contacts" element={<BouncedContactsPage />} />
```

Import the component at the top with the other lazy/page imports.

**Step 3: Add navigation link**

Add a link to the bounced contacts page in the admin navigation section of the sidebar/nav component. Find the existing admin nav items (sync-status, users, api-keys, etc.) and add "Bounced Contacts" with a `MailX` or `AlertCircle` icon.

**Step 4: Commit**

```bash
git add web/src/pages/admin/bounced-contacts.tsx web/src/App.tsx
git commit -m "feat: add bounced contacts admin page for email data cleanup"
```

---

## Task 15: Frontend — Bulk Email Settings in Admin

**Files:**
- Modify: `web/src/pages/settings.tsx`

**Step 1: Add BulkEmailSettingsSection**

In `web/src/pages/settings.tsx`, add a new Card section for bulk email settings. Only show it for admin users (check `isAdmin` from `useAuth()`).

Contents:
- Card with title "Bulk Email Settings"
- Description: "Configure daily email sending limits"
- Input for daily send limit (number)
- Progress bar showing current usage (daily_send_count / daily_send_limit)
- "Save" button that calls `api.updateBulkEmailSettings()`
- Uses `useQuery` for `getBulkEmailSettings` and `useMutation` for `updateBulkEmailSettings`

**Step 2: Commit**

```bash
git add web/src/pages/settings.tsx
git commit -m "feat: add bulk email rate limit settings to admin settings page"
```

---

## Task 16: OpenAPI Spec — Swagger Annotations

**Files:**
- Modify: `internal/api/bulk_email_handlers.go` (add swagger annotations)
- Modify: `internal/api/docs/types.go` (if new shared types needed)

**Step 1: Add swagger annotations to all handlers**

Ensure every handler in `bulk_email_handlers.go` has complete swagger annotations following the pattern in `view_handlers.go`. Tags: `bulk-email`. Security: `CookieAuth`.

**Step 2: Regenerate swagger**

Run: `make swag` (or `swag init -g cmd/api/main.go`)
Expected: `docs/swagger.json` and `docs/docs.go` updated with new endpoints.

**Step 3: Verify**

Run: `go build ./...`
Expected: Compiles without errors.

**Step 4: Commit**

```bash
git add internal/api/bulk_email_handlers.go internal/api/docs/ docs/
git commit -m "docs: add OpenAPI annotations for bulk email endpoints"
```

---

## Task 17: Integration Wiring — End-to-End Verification

**Files:**
- No new files — this is a verification task

**Step 1: Build everything**

Run: `cd /home/solo/development/customer360 && make build`
Expected: All binaries build successfully.

**Step 2: Run Go tests**

Run: `go test ./...`
Expected: All tests pass (existing + new).

**Step 3: Build frontend**

Run: `cd /home/solo/development/customer360/web && npm run build`
Expected: Frontend builds without TypeScript or bundling errors.

**Step 4: Run frontend tests**

Run: `cd /home/solo/development/customer360/web && npm run test:run`
Expected: All tests pass.

**Step 5: Final commit if any fixups needed**

```bash
git add -A
git commit -m "fix: resolve build/test issues from bulk email integration"
```

---

## Implementation Notes

### OAuth Scope Considerations
- The existing Gmail integration uses `gmail.readonly` scope. Sending requires `gmail.send` scope.
- The user's personal Google connection (via Settings > Personal Google Widget) will need to be re-authorized with the additional `gmail.send` scope to enable sending.
- The `handleCreateBulkEmailCampaign` handler should check if the user's integration has the send scope and return a clear error if not, prompting re-authorization.

### Goldmark vs HTML
- If using Tiptap (which outputs HTML), the backend can skip goldmark and work with HTML directly.
- Store `body_template` as HTML with merge field placeholders.
- Generate plain text by stripping HTML tags for the text/plain MIME part.
- This simplifies the stack and avoids Markdown round-trip issues.
- If this approach is taken, skip Task 3 (goldmark dependency) and adjust Task 5 accordingly.

### Rate Limit Counter Reset
- The daily counter reset is checked lazily: when `GetBulkEmailSettings` is called, if `count_reset_at` is before today's midnight UTC, reset the counter.
- No need for a cron job — just check on read.

### Bounce Detection (Future Enhancement)
- The bounce detection background job (checking Gmail for NDR messages) is a separate concern that can be built after the core send flow works.
- For the initial implementation, bounces can be manually marked or detected via Gmail API message label checks in a follow-up task.

### File Organization
- All new frontend components go under `web/src/components/bulk-email/` to keep them grouped.
- The `BulkEmailButton` goes under `data-table/` since it's a toolbar action for the data explorer.
