package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/time/rate"

	db "github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

const (
	bulkEmailWorkers   = 4
	bulkEmailRateLimit = 5 // sends per second
)

// bulkEmailFlushInterval is a var so tests can shorten the heartbeat cadence.
var bulkEmailFlushInterval = 2 * time.Second

// Campaign and recipient statuses. A recipient is claimed to 'sending' before
// the Gmail call so concurrent runs cannot double-send it; campaigns stay
// 'sending' until every recipient reaches a terminal state.
const (
	bulkCampaignStatusSending   = "sending"
	bulkCampaignStatusCompleted = "completed"
	bulkCampaignStatusPartial   = "partial"

	bulkRecipientStatusPending = "pending"
	bulkRecipientStatusSending = "sending"
	bulkRecipientStatusSent    = "sent"
	bulkRecipientStatusFailed  = "failed"
)

// emailSender is the subset of *google.GmailClient used to send one message.
// Tests inject a fake.
type emailSender interface {
	SendMessage(ctx context.Context, raw string) (*google.SentMessage, error)
}

// MergeFields holds the personalization fields for email template rendering.
type MergeFields struct {
	FirstName   string
	LastName    string
	FullName    string
	Email       string
	Title       string
	CompanyName string
}

// renderTemplate replaces {{field_name}} placeholders with actual values.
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

var htmlTagRegexp = regexp.MustCompile(`<[^>]*>`)
var multiNewlineRegexp = regexp.MustCompile(`\n{3,}`)

// stripHTMLTags removes HTML tags to produce a plain text version.
func stripHTMLTags(html string) string {
	plain := htmlTagRegexp.ReplaceAllString(html, "")
	// Collapse multiple blank lines
	plain = multiNewlineRegexp.ReplaceAllString(plain, "\n\n")
	return strings.TrimSpace(plain)
}

// buildRawEmail constructs a base64url-encoded RFC 2822 MIME message
// with multipart/alternative containing text/plain and text/html parts.
func buildRawEmail(from, to, subject, textBody, htmlBody string) (string, error) {
	var buf bytes.Buffer

	writer := multipart.NewWriter(&buf)

	// Write top-level headers
	fmt.Fprintf(&buf, "From: %s\r\n", (&mail.Address{Address: from}).String())
	fmt.Fprintf(&buf, "To: %s\r\n", (&mail.Address{Address: to}).String())
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%s\r\n", writer.Boundary())
	fmt.Fprintf(&buf, "\r\n")

	// text/plain part
	textHeader := make(textproto.MIMEHeader)
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	textPart, err := writer.CreatePart(textHeader)
	if err != nil {
		return "", fmt.Errorf("creating text part: %w", err)
	}
	if _, err := textPart.Write([]byte(textBody)); err != nil {
		return "", fmt.Errorf("writing text part: %w", err)
	}

	// text/html part
	htmlHeader := make(textproto.MIMEHeader)
	htmlHeader.Set("Content-Type", "text/html; charset=UTF-8")
	htmlPart, err := writer.CreatePart(htmlHeader)
	if err != nil {
		return "", fmt.Errorf("creating html part: %w", err)
	}
	if _, err := htmlPart.Write([]byte(htmlBody)); err != nil {
		return "", fmt.Errorf("writing html part: %w", err)
	}

	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("closing multipart writer: %w", err)
	}

	return base64.URLEncoding.EncodeToString(buf.Bytes()), nil
}

// resolveRecipientFields builds MergeFields from a pending recipient row
// and a pre-fetched map of company names.
func resolveRecipientFields(r db.ListPendingBulkEmailRecipientsRow, companyNames map[string]string) MergeFields {
	var fields MergeFields

	fields.Email = r.EmailAddress

	if r.FirstName.Valid {
		fields.FirstName = r.FirstName.String
	}
	if r.LastName.Valid {
		fields.LastName = r.LastName.String
	}
	if r.Title.Valid {
		fields.Title = r.Title.String
	}

	// Build FullName from FirstName + LastName
	fields.FullName = strings.TrimSpace(fields.FirstName + " " + fields.LastName)

	// Look up company name
	if r.CompanyID.Valid {
		companyID := uuidToString(r.CompanyID)
		if name, ok := companyNames[companyID]; ok {
			fields.CompanyName = name
		}
	}

	return fields
}

// sendCampaignEmails sends emails for all pending recipients in a campaign.
// It returns the number of successful and failed sends, incrementing the
// caller's counters as it goes (the heartbeat flusher reads them to detect
// progress). Sends are dispatched over a bounded worker pool gated by a shared
// rate limiter.
func (s *Server) sendCampaignEmails(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string, success, failure *atomic.Int64) (int, int) {
	// List pending recipients
	recipients, err := s.queries.ListPendingBulkEmailRecipients(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to list pending recipients",
			"campaign_id", uuidToString(campaign.ID),
			"error", err,
		)
		return 0, 0
	}

	if len(recipients) == 0 {
		s.logger.Info("no pending recipients for campaign",
			"campaign_id", uuidToString(campaign.ID),
		)
		return 0, 0
	}

	// Pre-fetch company names for all recipients
	companyNames := s.prefetchCompanyNames(ctx, recipients)

	limiter := rate.NewLimiter(rate.Limit(bulkEmailRateLimit), bulkEmailRateLimit)

	jobs := make(chan db.ListPendingBulkEmailRecipientsRow)
	var wg sync.WaitGroup
	for i := 0; i < bulkEmailWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				if err := limiter.Wait(ctx); err != nil {
					return
				}
				s.sendOneRecipient(ctx, campaign, sender, senderEmail, r, companyNames, success, failure)
			}
		}()
	}

	for _, r := range recipients {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return int(success.Load()), int(failure.Load())
		case jobs <- r:
		}
	}
	close(jobs)
	wg.Wait()

	return int(success.Load()), int(failure.Load())
}

// runCampaign sends a campaign's pending recipients to completion, periodically
// flushing progress to the campaign row (which also serves as a liveness
// heartbeat for the reconciler), then writes the terminal status. Safe to call
// from a background goroutine.
func (s *Server) runCampaign(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("runCampaign panic recovered", "campaign_id", uuidToString(campaign.ID), "panic", r)
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()

	var success, failure atomic.Int64
	stop := make(chan struct{})
	flusherDone := make(chan struct{})
	go func() {
		defer close(flusherDone)
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("bulk email flusher panic recovered", "campaign_id", uuidToString(campaign.ID), "panic", r)
			}
		}()
		t := time.NewTicker(bulkEmailFlushInterval)
		defer t.Stop()
		var lastFlushed int64 = -1
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				progress := success.Load() + failure.Load()
				if progress == lastFlushed {
					// No sends finished since the last flush: bump the liveness
					// heartbeat without recounting every recipient row.
					if err := s.queries.TouchBulkEmailCampaign(ctx, campaign.ID); err != nil {
						s.logger.Error("failed to touch campaign heartbeat", "campaign_id", uuidToString(campaign.ID), "error", err)
					}
					continue
				}
				lastFlushed = progress
				s.flushCampaignProgress(ctx, campaign.ID, bulkCampaignStatusSending)
			}
		}
	}()

	successCount, failureCount := s.sendCampaignEmails(ctx, campaign, sender, senderEmail, &success, &failure)

	// Stop the heartbeat flusher and WAIT for it to exit, so no late "sending"
	// flush can clobber the terminal status written below.
	close(stop)
	<-flusherDone

	// Finalize on a fresh context so the terminal write + quota refund survive
	// even if the 30-minute send budget (ctx) expired.
	finalizeCtx, finalizeCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer finalizeCancel()
	finalized := s.finalizeCampaign(finalizeCtx, campaign.ID)
	s.logger.Info("bulk email campaign run finished", "campaign_id", uuidToString(campaign.ID), "success", successCount, "failure", failureCount, "finalized", finalized)
}

// finalizeCampaign transitions a campaign out of 'sending' once no recipient
// work remains, and refunds quota for failed sends. The transition is guarded
// by status='sending' in SQL, so when two runs race only one performs it (and
// the refund), keeping the refund exactly-once. If recipients are still
// pending or in flight — e.g. the send budget expired mid-run — the campaign
// is left in 'sending' so the reconciler resumes it rather than stranding
// unsent recipients inside a terminal campaign. Returns whether the campaign
// is now (or was already) terminal.
func (s *Server) finalizeCampaign(ctx context.Context, campaignID pgtype.UUID) bool {
	counts, err := s.queries.CountBulkEmailRecipientStatuses(ctx, campaignID)
	if err != nil {
		// Can't tell whether work remains; leave 'sending' for the reconciler.
		s.logger.Error("finalize: failed to count recipient statuses", "campaign_id", uuidToString(campaignID), "error", err)
		return false
	}
	if counts.Pending > 0 || counts.Sending > 0 {
		s.flushCampaignProgress(ctx, campaignID, bulkCampaignStatusSending)
		s.logger.Info("finalize: recipients remain, leaving campaign for resume",
			"campaign_id", uuidToString(campaignID), "pending", counts.Pending, "in_flight", counts.Sending)
		return false
	}

	status := bulkCampaignStatusCompleted
	if counts.Failed > 0 {
		status = bulkCampaignStatusPartial
	}
	if _, err := s.queries.FinalizeBulkEmailCampaign(ctx, db.FinalizeBulkEmailCampaignParams{
		ID:           campaignID,
		Status:       status,
		SuccessCount: int32(counts.Sent),
		FailureCount: int32(counts.Failed),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true // another run already finalized (and refunded)
		}
		s.logger.Error("finalize: failed to write terminal status", "campaign_id", uuidToString(campaignID), "error", err)
		return false
	}
	// Quota was reserved for every recipient this campaign was asked to send;
	// refund the failed ones so net consumption equals successful sends.
	s.refundQuotaWithRetry(ctx, int32(counts.Failed))
	return true
}

// refundQuotaWithRetry returns reserved quota, retrying transient failures so a
// DB blip doesn't permanently consume daily quota for sends that never happened.
func (s *Server) refundQuotaWithRetry(ctx context.Context, n int32) {
	if n <= 0 {
		return
	}
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		if err = s.queries.RefundBulkEmailQuota(ctx, n); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			s.logger.Error("failed to refund bulk email quota (context done)", "n", n, "error", err)
			return
		case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
		}
	}
	s.logger.Error("failed to refund bulk email quota after retries", "n", n, "error", err)
}

// flushCampaignProgress recomputes counts from recipient rows and writes them to
// the campaign (updated_at = NOW() is the heartbeat). Authoritative + resume-safe.
func (s *Server) flushCampaignProgress(ctx context.Context, campaignID pgtype.UUID, status string) {
	counts, err := s.queries.CountBulkEmailRecipientStatuses(ctx, campaignID)
	if err != nil {
		s.logger.Error("failed to count recipient statuses",
			"campaign_id", uuidToString(campaignID),
			"error", err,
		)
		return
	}
	if err := s.queries.UpdateBulkEmailCampaignCounts(ctx, db.UpdateBulkEmailCampaignCountsParams{
		ID:           campaignID,
		SuccessCount: int32(counts.Sent),
		FailureCount: int32(counts.Failed),
		Status:       status,
	}); err != nil {
		s.logger.Error("failed to flush campaign progress",
			"campaign_id", uuidToString(campaignID),
			"error", err,
		)
	}
}

// sendOneRecipient renders, builds, sends, and records the status for a single
// recipient, incrementing the success/failure counters. A recover guard ensures
// a panic in one send cannot crash the worker pool.
func (s *Server) sendOneRecipient(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string, recipient db.ListPendingBulkEmailRecipientsRow, companyNames map[string]string, success, failure *atomic.Int64) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("bulk email send panic",
				"recipient_id", uuidToString(recipient.ID),
				"panic", r,
			)
			failure.Add(1)
		}
	}()

	recipientID := recipient.ID

	// Claim the recipient (pending → sending) before doing any work. The claim
	// is atomic, so when a resumed run races the original — or the pending list
	// was read before another run finished — only one of them sends; the loser
	// skips. This is what keeps delivery at-most-once per recipient.
	if _, err := s.queries.ClaimBulkEmailRecipient(ctx, recipientID); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.logger.Error("failed to claim recipient",
				"recipient_id", uuidToString(recipientID),
				"error", err,
			)
		}
		return
	}

	// Resolve merge fields
	fields := resolveRecipientFields(recipient, companyNames)

	// Render subject and body templates
	subject := renderTemplate(campaign.SubjectTemplate, fields)
	htmlBody := renderTemplate(campaign.BodyTemplate, fields)

	// Derive plain text from HTML for the text/plain MIME part
	plainBody := stripHTMLTags(htmlBody)

	// Build MIME message
	raw, err := buildRawEmail(senderEmail, recipient.EmailAddress, subject, plainBody, htmlBody)
	if err != nil {
		s.logger.Error("failed to build raw email",
			"recipient_id", uuidToString(recipientID),
			"error", err,
		)
		s.recordSendFailure(ctx, recipientID, fmt.Sprintf("MIME construction: %v", err))
		failure.Add(1)
		return
	}

	// Send via Gmail API
	sent, err := sender.SendMessage(ctx, raw)
	if err != nil {
		s.logger.Error("failed to send email",
			"recipient_id", uuidToString(recipientID),
			"email", recipient.EmailAddress,
			"error", err,
		)
		// Produce a user-friendly error message
		errMsg := s.formatGmailSendError(err)
		s.recordSendFailure(ctx, recipientID, errMsg)
		failure.Add(1)
		return
	}

	// Record success
	now := time.Now()
	if err := s.queries.UpdateBulkEmailRecipientStatus(ctx, db.UpdateBulkEmailRecipientStatusParams{
		ID:             recipientID,
		Status:         bulkRecipientStatusSent,
		ErrorMessage:   pgtype.Text{},
		GmailMessageID: pgtype.Text{String: sent.ID, Valid: true},
		SentAt:         pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		s.logger.Error("failed to record send success",
			"recipient_id", uuidToString(recipientID),
			"error", err,
		)
	}

	s.logger.Info("email sent successfully",
		"recipient_id", uuidToString(recipientID),
		"email", recipient.EmailAddress,
		"gmail_message_id", sent.ID,
	)
	success.Add(1)
}

// formatGmailSendError converts a Gmail API error into a user-friendly message.
func (s *Server) formatGmailSendError(err error) string {
	errStr := err.Error()

	// Check for common error patterns and return friendly messages
	switch {
	case strings.Contains(errStr, "ACCESS_TOKEN_SCOPE_INSUFFICIENT") ||
		strings.Contains(errStr, "insufficientPermissions"):
		return "Gmail permissions expired. Please reconnect your Google account in Settings."
	case strings.Contains(errStr, "invalid_grant") ||
		strings.Contains(errStr, "Token has been expired or revoked"):
		return "Gmail authorization expired. Please reconnect your Google account in Settings."
	case strings.Contains(errStr, "Mail service not enabled"):
		return "Gmail service not enabled for this account."
	case strings.Contains(errStr, "User-rate limit exceeded"):
		return "Gmail rate limit exceeded. Try again later."
	case strings.Contains(errStr, "Invalid To header"):
		return "Invalid email address format."
	default:
		// For unknown errors, truncate and return a generic message with some context
		if len(errStr) > 100 {
			return "Send failed: " + errStr[:100] + "..."
		}
		return "Send failed: " + errStr
	}
}

// recordSendFailure updates a recipient's status to "failed" with the given error message.
func (s *Server) recordSendFailure(ctx context.Context, recipientID pgtype.UUID, errMsg string) {
	if err := s.queries.UpdateBulkEmailRecipientStatus(ctx, db.UpdateBulkEmailRecipientStatusParams{
		ID:           recipientID,
		Status:       bulkRecipientStatusFailed,
		ErrorMessage: pgtype.Text{String: errMsg, Valid: true},
	}); err != nil {
		s.logger.Error("failed to record send failure",
			"recipient_id", uuidToString(recipientID),
			"error", err,
		)
	}
}

// prefetchCompanyNames builds a map of company_id -> company name
// by looking up each unique company ID from the recipient list.
func (s *Server) prefetchCompanyNames(ctx context.Context, recipients []db.ListPendingBulkEmailRecipientsRow) map[string]string {
	companyNames := make(map[string]string)

	for _, r := range recipients {
		if !r.CompanyID.Valid {
			continue
		}
		companyID := uuidToString(r.CompanyID)
		if _, exists := companyNames[companyID]; exists {
			continue
		}

		company, err := s.queries.GetCompanyByID(ctx, r.CompanyID)
		if err != nil {
			s.logger.Warn("failed to fetch company name",
				"company_id", companyID,
				"error", err,
			)
			continue
		}
		if company.Name.Valid {
			companyNames[companyID] = company.Name.String
		}
	}

	return companyNames
}

// findPrimaryCampaignCompany returns the company ID of the first recipient
// that has an associated end user with a company. Returns an invalid UUID
// if no company is found.
func (s *Server) findPrimaryCampaignCompany(ctx context.Context, campaignID pgtype.UUID) pgtype.UUID {
	recipients, err := s.queries.ListBulkEmailRecipientsByCampaign(ctx, campaignID)
	if err != nil {
		return pgtype.UUID{}
	}
	for _, r := range recipients {
		if !r.EndUserID.Valid {
			continue
		}
		endUser, err := s.queries.GetEndUserByID(ctx, r.EndUserID)
		if err != nil {
			continue
		}
		if endUser.CompanyID.Valid {
			return endUser.CompanyID
		}
	}
	return pgtype.UUID{}
}
