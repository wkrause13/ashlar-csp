package google

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// DomainLookup maps domains to company IDs for email filtering
type DomainLookup struct {
	// domainToCompany maps lowercase domain -> winning company UUID (customer-first
	// then alphabetical). Used by single-claimant lookups for back-compat.
	domainToCompany map[string]pgtype.UUID
	// domainToCompanies maps lowercase domain -> ALL claiming companies in priority
	// order. Used by FindCompanyByDomainsAndTitle so a meeting whose attendees
	// include a shared/consulting domain can still surface every claimant for
	// title-based disambiguation.
	domainToCompanies map[string][]pgtype.UUID
	// companyNames maps company UUID -> company name (for logging)
	companyNames map[string]string
	// companyTypes maps company UUID -> SF Type (lowercased), for collision logging
	companyTypes map[string]string
}

// NewDomainLookup creates a domain lookup from the database.
// ListCompanyDomains returns customer accounts before non-customers, then
// alphabetical, so first-write-wins routes domain collisions to a Customer
// over a Prospect/Ex-Customer. If logger is non-nil, warns whenever a
// collision is detected so the underlying SF data can be cleaned up.
func NewDomainLookup(ctx context.Context, queries db.Querier, logger *slog.Logger) (*DomainLookup, error) {
	companies, err := queries.ListCompanyDomains(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing company domains: %w", err)
	}

	lookup := &DomainLookup{
		domainToCompany:   make(map[string]pgtype.UUID),
		domainToCompanies: make(map[string][]pgtype.UUID),
		companyNames:      make(map[string]string),
		companyTypes:      make(map[string]string),
	}

	for _, c := range companies {
		// Store company name for logging
		companyKey := formatUUIDBytes(c.ID.Bytes)
		if c.Name.Valid {
			lookup.companyNames[companyKey] = c.Name.String
		}
		lookup.companyTypes[companyKey] = c.AccountType

		// Collect all domains for this company
		var allDomains []string

		// Parse comma-separated domains from company_domains field
		if c.CompanyDomains.Valid && c.CompanyDomains.String != "" {
			domains := strings.Split(c.CompanyDomains.String, ",")
			for _, domain := range domains {
				domain = strings.TrimSpace(strings.ToLower(domain))
				if domain != "" {
					allDomains = append(allDomains, domain)
				}
			}
		}

		// Extract domain from website field as fallback
		if c.Website.Valid && c.Website.String != "" {
			if domain := extractDomainFromWebsite(c.Website.String); domain != "" {
				allDomains = append(allDomains, domain)
			}
		}

		// Store mapping. domainToCompany is single-claimant (first wins under
		// customer-first ordering). domainToCompanies appends every claimant
		// in priority order so callers can disambiguate via title.
		for _, domain := range allDomains {
			if existingID, exists := lookup.domainToCompany[domain]; exists {
				if logger != nil {
					existingKey := formatUUIDBytes(existingID.Bytes)
					logger.Warn("domain claimed by multiple companies; customer-first then alphabetical wins",
						"domain", domain,
						"winner", lookup.companyNames[existingKey],
						"winner_type", lookup.companyTypes[existingKey],
						"loser", c.Name.String,
						"loser_type", c.AccountType)
				}
			} else {
				lookup.domainToCompany[domain] = c.ID
			}
			lookup.domainToCompanies[domain] = append(lookup.domainToCompanies[domain], c.ID)
		}
	}

	return lookup, nil
}

// FindCompanyByDomains looks up a company ID from a list of domains
// Returns the first matching company ID, or nil if no match
func (l *DomainLookup) FindCompanyByDomains(domains []string) *pgtype.UUID {
	return l.FindCompanyByDomainsExcluding(domains, "")
}

// FindCompanyByDomainsExcluding is like FindCompanyByDomains but skips any
// occurrence of excludeDomain. Used to avoid matching the integration's own
// org (e.g. solo.io for a user@solo.io mailbox) when an external counterparty
// is also present in the same email.
func (l *DomainLookup) FindCompanyByDomainsExcluding(domains []string, excludeDomain string) *pgtype.UUID {
	excludeDomain = strings.ToLower(strings.TrimSpace(excludeDomain))
	for _, domain := range domains {
		domain = strings.ToLower(domain)
		if excludeDomain != "" && domain == excludeDomain {
			continue
		}
		if companyID, ok := l.domainToCompany[domain]; ok {
			return &companyID
		}
	}
	return nil
}

// FindCompanyByDomainsAndTitle is the title-aware variant. It collects every
// company that claims any attendee domain (so a domain shared between two
// accounts -- e.g. a consulting firm's domain that appears in multiple
// customers' meetings -- contributes both candidates) and then disambiguates
// by scanning the title for the first significant word of each candidate's
// name. If exactly one candidate's name appears as a whole word in the title,
// it wins. Otherwise we fall back to first-by-attendee-position, matching the
// behavior of FindCompanyByDomainsExcluding.
//
// title may be empty, in which case the function reduces to the fallback.
func (l *DomainLookup) FindCompanyByDomainsAndTitle(domains []string, excludeDomain, title string) *pgtype.UUID {
	if l == nil {
		return nil
	}
	excludeDomain = strings.ToLower(strings.TrimSpace(excludeDomain))

	type cand struct {
		id  pgtype.UUID
		pos int
	}
	seen := make(map[string]bool)
	var candidates []cand

	for i, raw := range domains {
		d := strings.ToLower(strings.TrimSpace(raw))
		if d == "" || (excludeDomain != "" && d == excludeDomain) {
			continue
		}
		ids := l.domainToCompanies[d]
		if len(ids) == 0 {
			// Back-compat: tests / older callers may only populate domainToCompany
			if id, ok := l.domainToCompany[d]; ok {
				ids = []pgtype.UUID{id}
			}
		}
		for _, id := range ids {
			key := formatUUIDBytes(id.Bytes)
			if seen[key] {
				continue
			}
			seen[key] = true
			candidates = append(candidates, cand{id: id, pos: i})
		}
	}

	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		id := candidates[0].id
		return &id
	}

	titleLower := strings.ToLower(title)
	if titleLower != "" {
		var hits []cand
		for _, c := range candidates {
			kw := strings.ToLower(firstSignificantWord(l.GetCompanyName(c.id)))
			if kw != "" && containsAsWord(titleLower, kw) {
				hits = append(hits, c)
			}
		}
		if len(hits) == 1 {
			id := hits[0].id
			return &id
		}
		if len(hits) > 1 {
			best := hits[0]
			for _, h := range hits[1:] {
				if h.pos < best.pos {
					best = h
				}
			}
			id := best.id
			return &id
		}
	}

	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.pos < best.pos {
			best = c
		}
	}
	id := best.id
	return &id
}

// firstSignificantWord returns the first non-trivial word of name, lowercased
// internally for matching. Skips leading articles ("the", "a", "an") and trims
// trailing punctuation. Returns "" if name is empty/blank.
func firstSignificantWord(name string) string {
	skip := map[string]bool{"the": true, "a": true, "an": true}
	for _, raw := range strings.Fields(name) {
		w := strings.Trim(raw, ".,;:()[]\"'")
		if w == "" {
			continue
		}
		if skip[strings.ToLower(w)] {
			continue
		}
		return w
	}
	return ""
}

// containsAsWord returns true if needle (lowercase) appears in haystack
// (lowercase) bounded on both sides by non-word characters or string edges.
// Word characters are [a-z0-9_]; hyphens are treated as boundaries so
// "ab-inbev" matches inside "Bees AB-InBev meeting" but "eng" does NOT
// match inside "engineering".
func containsAsWord(haystack, needle string) bool {
	if needle == "" || len(needle) > len(haystack) {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] != needle {
			continue
		}
		if i > 0 && isWordByte(haystack[i-1]) {
			continue
		}
		if i+len(needle) < len(haystack) && isWordByte(haystack[i+len(needle)]) {
			continue
		}
		return true
	}
	return false
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

// GetCompanyName returns the company name for a UUID (for logging)
func (l *DomainLookup) GetCompanyName(id pgtype.UUID) string {
	key := formatUUIDBytes(id.Bytes)
	if name, ok := l.companyNames[key]; ok {
		return name
	}
	return "Unknown"
}

// DomainCount returns the number of domains in the lookup
func (l *DomainLookup) DomainCount() int {
	return len(l.domainToCompany)
}

// CompanyCount returns the number of unique companies
func (l *DomainLookup) CompanyCount() int {
	return len(l.companyNames)
}

// formatUUIDBytes formats UUID bytes to string
func formatUUIDBytes(bytes [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}

// extractDomainFromWebsite extracts the domain from a website URL
// e.g., "https://www.hsbc.com" -> "hsbc.com"
func extractDomainFromWebsite(website string) string {
	website = strings.TrimSpace(website)
	if website == "" {
		return ""
	}

	// Add scheme if missing to help URL parsing
	if !strings.Contains(website, "://") {
		website = "https://" + website
	}

	parsed, err := url.Parse(website)
	if err != nil {
		return ""
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return ""
	}

	// Remove www. prefix to get the base domain
	host = strings.TrimPrefix(host, "www.")

	return host
}

// GmailSyncer handles syncing Gmail messages to the database
type GmailSyncer struct {
	queries            db.Querier
	oauthClient        *OAuthClient
	logger             *slog.Logger
	domainLookup       *DomainLookup
	interactionCreator *EmailInteractionCreator
	// userDomain is the domain of the integration's connected_email. It is
	// excluded from company-domain matching so that, e.g. a user@solo.io
	// emailing someone@ara.com is attributed to ARA rather than to whichever
	// of {solo.io, ara.com} happened to win a non-deterministic lookup.
	userDomain string
}

// NewGmailSyncer creates a new Gmail syncer
func NewGmailSyncer(queries db.Querier, oauthClient *OAuthClient, logger *slog.Logger) *GmailSyncer {
	return &GmailSyncer{
		queries:            queries,
		oauthClient:        oauthClient,
		logger:             logger,
		interactionCreator: NewEmailInteractionCreator(logger),
	}
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	MessagesProcessed int
	MessagesSaved     int
	MessagesFiltered  int
	Errors            int
	NewHistoryID      string
}

// SyncIntegration syncs Gmail for a specific integration
func (s *GmailSyncer) SyncIntegration(ctx context.Context, integration db.GoogleIntegration) (*SyncResult, error) {
	s.logger.Info("starting Gmail sync",
		"email", integration.ConnectedEmail,
		"has_history_id", integration.GmailHistoryID.Valid)

	// Build domain lookup
	var err error
	s.domainLookup, err = NewDomainLookup(ctx, s.queries, s.logger)
	if err != nil {
		return nil, fmt.Errorf("building domain lookup: %w", err)
	}

	s.userDomain = ExtractDomain(integration.ConnectedEmail)

	s.logger.Info("loaded company domains",
		"domains", s.domainLookup.DomainCount(),
		"companies", s.domainLookup.CompanyCount())

	if s.domainLookup.DomainCount() == 0 {
		s.logger.Warn("no company domains configured - no emails will be synced")
		return &SyncResult{}, nil
	}

	// Check if access token needs refresh
	if time.Now().After(integration.TokenExpiry.Time) {
		s.logger.Info("refreshing access token")
		tokenResp, err := s.oauthClient.RefreshAccessToken(ctx, integration.RefreshToken)
		if err != nil {
			return nil, fmt.Errorf("refreshing access token: %w", err)
		}

		// Update tokens in database
		expiry := CalculateExpiry(tokenResp.ExpiresIn)
		integration, err = s.queries.UpdateGoogleIntegrationTokens(ctx, db.UpdateGoogleIntegrationTokensParams{
			ID:           integration.ID,
			AccessToken:  tokenResp.AccessToken,
			RefreshToken: tokenResp.RefreshToken, // May be empty, COALESCE in query handles this
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
		})
		if err != nil {
			return nil, fmt.Errorf("updating tokens: %w", err)
		}
	}

	// Create Gmail client with current access token
	gmailClient := NewGmailClient(integration.AccessToken)

	var result *SyncResult

	if integration.GmailHistoryID.Valid && integration.GmailHistoryID.String != "" {
		// Incremental sync using History API
		result, err = s.incrementalSync(ctx, gmailClient, integration)
	} else {
		// Initial sync - fetch last 30 days
		result, err = s.initialSync(ctx, gmailClient, integration)
	}

	if err != nil {
		// Record the error for this integration using a detached context: ctx
		// may already be canceled (a per-integration timeout is the common
		// failure here), and reusing it would also abort this status write, so
		// the failure would never be persisted.
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		_ = s.queries.UpdateGmailSyncError(writeCtx, db.UpdateGmailSyncErrorParams{
			ID:             integration.ID,
			GmailSyncError: pgtype.Text{String: err.Error(), Valid: true},
		})
		cancel()
		return result, err
	}

	// Update sync cursor if we have a new history ID (also sets status to success)
	if result.NewHistoryID != "" {
		err = s.queries.UpdateGmailSyncCursor(ctx, db.UpdateGmailSyncCursorParams{
			ID:             integration.ID,
			GmailHistoryID: pgtype.Text{String: result.NewHistoryID, Valid: true},
		})
		if err != nil {
			s.logger.Error("failed to update sync cursor", "error", err)
		}
	} else {
		// Still update the last sync timestamp even without a new history ID
		err = s.queries.UpdateGmailLastSyncAt(ctx, integration.ID)
		if err != nil {
			s.logger.Error("failed to update last sync timestamp", "error", err)
		}
	}

	s.logger.Info("Gmail sync complete",
		"email", integration.ConnectedEmail,
		"processed", result.MessagesProcessed,
		"saved", result.MessagesSaved,
		"filtered", result.MessagesFiltered,
		"errors", result.Errors)

	return result, nil
}

// initialSync performs the first sync - fetches last 18 months of emails
func (s *GmailSyncer) initialSync(ctx context.Context, client *GmailClient, integration db.GoogleIntegration) (*SyncResult, error) {
	s.logger.Info("performing initial Gmail sync (last 18 months)")

	result := &SyncResult{}

	// Get current historyId first
	profile, err := client.GetProfile(ctx)
	if err != nil {
		return result, fmt.Errorf("getting profile: %w", err)
	}
	result.NewHistoryID = profile.HistoryID

	// Query for emails from last 18 months
	eighteenMonthsAgo := time.Now().AddDate(-1, -6, 0)
	query := fmt.Sprintf("after:%d", eighteenMonthsAgo.Unix())

	var pageToken string
	for {
		// List messages
		listResp, err := client.ListMessages(ctx, query, 100, pageToken)
		if err != nil {
			return result, fmt.Errorf("listing messages: %w", err)
		}

		if len(listResp.Messages) == 0 {
			break
		}

		// Process each message
		for _, msgRef := range listResp.Messages {
			result.MessagesProcessed++

			if err := s.processMessage(ctx, client, integration.ID, msgRef.ID); err != nil {
				s.logger.Error("failed to process message", "id", msgRef.ID, "error", err)
				result.Errors++
				continue
			}
		}

		// Check for more pages
		if listResp.NextPageToken == "" {
			break
		}
		pageToken = listResp.NextPageToken
	}

	// Calculate filtered count
	result.MessagesFiltered = result.MessagesProcessed - result.MessagesSaved - result.Errors

	return result, nil
}

// incrementalSync uses the History API to fetch only new messages
func (s *GmailSyncer) incrementalSync(ctx context.Context, client *GmailClient, integration db.GoogleIntegration) (*SyncResult, error) {
	s.logger.Info("performing incremental Gmail sync", "history_id", integration.GmailHistoryID.String)

	result := &SyncResult{}

	// Get current profile for new historyId
	profile, err := client.GetProfile(ctx)
	if err != nil {
		return result, fmt.Errorf("getting profile: %w", err)
	}
	result.NewHistoryID = profile.HistoryID

	// If historyId hasn't changed, nothing to do
	if integration.GmailHistoryID.String == profile.HistoryID {
		s.logger.Info("no new history, skipping sync")
		return result, nil
	}

	// Collect all new message IDs from history
	messageIDs := make(map[string]struct{})
	var pageToken string

	for {
		historyResp, err := client.ListHistory(ctx, integration.GmailHistoryID.String, pageToken)
		if err != nil {
			// History ID may be too old - fall back to initial sync
			if strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "historyId") {
				s.logger.Warn("history ID expired, falling back to initial sync")
				return s.initialSync(ctx, client, integration)
			}
			return result, fmt.Errorf("listing history: %w", err)
		}

		for _, h := range historyResp.History {
			for _, added := range h.MessagesAdded {
				messageIDs[added.Message.ID] = struct{}{}
			}
		}

		if historyResp.NextPageToken == "" {
			break
		}
		pageToken = historyResp.NextPageToken
	}

	s.logger.Info("found new messages in history", "count", len(messageIDs))

	// Process each new message
	for msgID := range messageIDs {
		result.MessagesProcessed++

		if err := s.processMessage(ctx, client, integration.ID, msgID); err != nil {
			s.logger.Error("failed to process message", "id", msgID, "error", err)
			result.Errors++
			continue
		}
	}

	// Calculate filtered count
	result.MessagesFiltered = result.MessagesProcessed - result.MessagesSaved - result.Errors

	return result, nil
}

// processMessage fetches, filters, and saves a single message
func (s *GmailSyncer) processMessage(ctx context.Context, client *GmailClient, integrationID pgtype.UUID, messageID string) error {
	// Fetch full message
	msg, err := client.GetMessage(ctx, messageID)
	if err != nil {
		return fmt.Errorf("fetching message: %w", err)
	}

	// Parse the message
	email, err := ParseMessage(msg)
	if err != nil {
		return fmt.Errorf("parsing message: %w", err)
	}

	// Check if email should be excluded (e.g. sent to support)
	if ShouldExcludeEmail(email) {
		s.logger.Debug("skipping email to support", "id", messageID, "subject", email.Subject)
		return nil
	}

	// Extract domains from the email
	domains := ExtractDomainsFromEmail(email)

	// If the sender is automated (notifications@, noreply@, etc.), drop the
	// From's domain from the candidate list. Otherwise vendor system mail
	// gets attributed to that vendor's customer record (e.g.
	// notifications@calendly.com → Calendly). The email may still match via
	// to/cc, in which case it belongs to that recipient's company.
	if IsAutomatedSender(email.From) {
		if fromDomain := ExtractDomain(email.From); fromDomain != "" {
			filtered := make([]string, 0, len(domains))
			for _, d := range domains {
				if d != fromDomain {
					filtered = append(filtered, d)
				}
			}
			domains = filtered
		}
	}

	// Check if any external domain matches a company. The integration's own
	// domain is excluded so emails between the user and an external party are
	// always attributed to the external company. Subject is passed in so a
	// shared/consulting domain can be disambiguated when the subject names
	// one of the candidate companies.
	companyID := s.domainLookup.FindCompanyByDomainsAndTitle(domains, s.userDomain, email.Subject)
	if companyID == nil {
		// No matching company - skip this email
		return nil
	}

	// Save the email
	_, err = s.queries.UpsertGmailEmail(ctx, db.UpsertGmailEmailParams{
		IntegrationID: integrationID,
		MessageID:     email.MessageID,
		ThreadID:      email.ThreadID,
		FromAddress:   email.From,
		ToAddresses:   email.To,
		CcAddresses:   email.CC,
		BccAddresses:  email.BCC,
		Subject:       pgtype.Text{String: email.Subject, Valid: email.Subject != ""},
		Snippet:       pgtype.Text{String: email.Snippet, Valid: email.Snippet != ""},
		BodyText:      pgtype.Text{String: email.BodyText, Valid: email.BodyText != ""},
		BodyHtml:      pgtype.Text{String: email.BodyHTML, Valid: email.BodyHTML != ""},
		BodyClean:     pgtype.Text{String: email.BodyClean, Valid: email.BodyClean != ""},
		LabelIds:      email.LabelIDs,
		ReceivedAt:    pgtype.Timestamptz{Time: email.ReceivedAt, Valid: !email.ReceivedAt.IsZero()},
		InternalDate:  pgtype.Timestamptz{Time: email.InternalDate, Valid: !email.InternalDate.IsZero()},
	})
	if err != nil {
		return fmt.Errorf("upserting email: %w", err)
	}

	// Link email to company
	// First get the email ID by fetching it back
	savedEmail, err := s.queries.GetGmailEmailByMessageID(ctx, db.GetGmailEmailByMessageIDParams{
		IntegrationID: integrationID,
		MessageID:     email.MessageID,
	})
	if err != nil {
		return fmt.Errorf("fetching saved email: %w", err)
	}

	err = s.queries.LinkGmailEmailToCompany(ctx, db.LinkGmailEmailToCompanyParams{
		ID:        savedEmail.ID,
		CompanyID: *companyID,
	})
	if err != nil {
		return fmt.Errorf("linking email to company: %w", err)
	}

	// Create interaction job first (ensures we can retry if inline creation fails)
	_, jobErr := s.queries.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
		SourceType:     "gmail_email",
		SourceRecordID: savedEmail.ID,
		CompanyID:      *companyID,
	})
	if jobErr != nil {
		s.logger.Warn("failed to create interaction job",
			"email_id", savedEmail.ID,
			"error", jobErr)
	}

	// Try inline creation
	if err := s.interactionCreator.CreateFromEmail(ctx, s.queries, savedEmail, *companyID); err != nil {
		s.logger.Warn("failed to create interaction for email",
			"email_id", savedEmail.ID,
			"error", err)
		// Mark job as failed for retry
		_ = s.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
			SourceType:     "gmail_email",
			SourceRecordID: savedEmail.ID,
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
	} else {
		// Mark job as completed
		_ = s.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
			SourceType:     "gmail_email",
			SourceRecordID: savedEmail.ID,
		})
	}

	// Save participants and link to end users
	s.saveEmailParticipants(ctx, savedEmail.ID, email, *companyID)

	// Save attachments (including inline images)
	for _, att := range email.Attachments {
		// If data is missing (large attachment), fetch it
		data := att.Data
		if len(data) == 0 && att.AttachmentID != "" {
			fetchedData, err := client.GetAttachment(ctx, email.MessageID, att.AttachmentID)
			if err != nil {
				s.logger.Warn("failed to fetch attachment", "id", att.AttachmentID, "error", err)
				continue
			}
			data = fetchedData
		}

		if len(data) > 0 {
			_, err = s.queries.CreateGmailAttachment(ctx, db.CreateGmailAttachmentParams{
				EmailID:     savedEmail.ID,
				ContentID:   pgtype.Text{String: att.ContentID, Valid: att.ContentID != ""},
				Filename:    pgtype.Text{String: att.Filename, Valid: att.Filename != ""},
				ContentType: pgtype.Text{String: att.ContentType, Valid: att.ContentType != ""},
				Size:        pgtype.Int4{Int32: int32(len(data)), Valid: true},
				Data:        data,
			})
			if err != nil {
				s.logger.Warn("failed to save attachment", "filename", att.Filename, "error", err)
			}
		}
	}

	s.logger.Debug("saved email",
		"subject", email.Subject,
		"from", email.From,
		"company", s.domainLookup.GetCompanyName(*companyID),
		"attachments", len(email.Attachments))

	return nil
}

// saveEmailParticipants saves email participants and links them to end users
func (s *GmailSyncer) saveEmailParticipants(ctx context.Context, emailID pgtype.UUID, email *ParsedEmail, companyID pgtype.UUID) {
	// Save from participant
	s.saveParticipant(ctx, emailID, email.From, "", "from", companyID)

	// Save to participants
	for _, addr := range email.To {
		s.saveParticipant(ctx, emailID, addr, "", "to", companyID)
	}

	// Save cc participants
	for _, addr := range email.CC {
		s.saveParticipant(ctx, emailID, addr, "", "cc", companyID)
	}

	// Save bcc participants
	for _, addr := range email.BCC {
		s.saveParticipant(ctx, emailID, addr, "", "bcc", companyID)
	}
}

// saveParticipant saves a single email participant with end user linking
func (s *GmailSyncer) saveParticipant(ctx context.Context, emailID pgtype.UUID, email, name, participantType string, companyID pgtype.UUID) {
	if email == "" {
		return
	}

	// Try to find matching end user by email
	var endUserID pgtype.UUID

	// First try to find by email and company
	endUser, err := s.queries.GetEndUserByEmailAndCompany(ctx, db.GetEndUserByEmailAndCompanyParams{
		Lower:     email,
		CompanyID: companyID,
	})
	if err == nil {
		endUserID = endUser.ID
	} else {
		// Try just by email
		endUser, err := s.queries.GetEndUserByEmail(ctx, email)
		if err == nil {
			endUserID = endUser.ID
		}
	}

	_, err = s.queries.UpsertGmailEmailParticipant(ctx, db.UpsertGmailEmailParticipantParams{
		EmailID:         emailID,
		Email:           email,
		Name:            pgtype.Text{String: name, Valid: name != ""},
		ParticipantType: participantType,
		EndUserID:       endUserID,
	})
	if err != nil {
		s.logger.Warn("failed to save email participant",
			"email", email,
			"type", participantType,
			"error", err)
	}
}
