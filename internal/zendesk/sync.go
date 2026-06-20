package zendesk

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// DomainLookup maps domains to company IDs for ticket filtering
type DomainLookup struct {
	// domainToCompany maps lowercase domain -> company UUID
	domainToCompany map[string]pgtype.UUID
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
		domainToCompany: make(map[string]pgtype.UUID),
		companyNames:    make(map[string]string),
		companyTypes:    make(map[string]string),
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

		// Store mapping (first company wins if duplicate domains)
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
				continue
			}
			lookup.domainToCompany[domain] = c.ID
		}
	}

	return lookup, nil
}

// FindCompanyByDomain looks up a company ID from a domain
func (l *DomainLookup) FindCompanyByDomain(domain string) *pgtype.UUID {
	domain = strings.ToLower(domain)
	if companyID, ok := l.domainToCompany[domain]; ok {
		return &companyID
	}
	return nil
}

// FindCompanyByDomains looks up a company ID from a list of domains
func (l *DomainLookup) FindCompanyByDomains(domains []string) *pgtype.UUID {
	for _, domain := range domains {
		if id := l.FindCompanyByDomain(domain); id != nil {
			return id
		}
	}
	return nil
}

// FindCompanyByEmail looks up a company by email domain
func (l *DomainLookup) FindCompanyByEmail(email string) *pgtype.UUID {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return nil
	}
	return l.FindCompanyByDomain(parts[1])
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

// formatUUIDBytes formats UUID bytes to string
func formatUUIDBytes(bytes [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}

// extractDomainFromWebsite extracts the domain from a website URL
func extractDomainFromWebsite(website string) string {
	website = strings.TrimSpace(website)
	if website == "" {
		return ""
	}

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

	host = strings.TrimPrefix(host, "www.")
	return host
}

// Syncer handles syncing Zendesk tickets to the database.
//
// domainLookup is held in an atomic.Pointer so a single Syncer instance is
// safe to share between the polling Sync() path (which Store()s a freshly
// built lookup each run) and the webhook UpsertTicketFromPayload path (which
// Load()s the installed lookup from a request goroutine). In the current
// deployment these are separate processes with separate Syncers — the atomic
// is defensive against a future change that fuses them. All reads go through
// Load(), all writes through Store().
type Syncer struct {
	client             ZendeskClient
	queries            db.Querier
	logger             *slog.Logger
	domainLookup       atomic.Pointer[DomainLookup]
	interactionCreator *CommentInteractionCreator
	attachmentUploader AttachmentUploader
}

// NewSyncer creates a new Zendesk syncer
func NewSyncer(client ZendeskClient, queries db.Querier, logger *slog.Logger) *Syncer {
	return &Syncer{
		client:             client,
		queries:            queries,
		logger:             logger,
		interactionCreator: NewCommentInteractionCreator(logger),
	}
}

// SetAttachmentUploader configures an attachment uploader for the syncer.
// When set, comment attachments are uploaded to the configured storage backend.
func (s *Syncer) SetAttachmentUploader(uploader AttachmentUploader) {
	s.attachmentUploader = uploader
}

// SetDomainLookup installs the DomainLookup used to map ticket
// requester/organization domains onto company UUIDs. The polling Sync() path
// rebuilds this every run; long-lived consumers (the webhook handler) must
// install one up front via this setter — UpsertTicketFromPayload derefs the
// lookup unconditionally, so a missing one panics.
//
// A nil lookup is rejected with a panic at the call site so misconfigured
// callers fail loudly during startup rather than silently nil-dereffing on
// the first webhook delivery.
func (s *Syncer) SetDomainLookup(lookup *DomainLookup) {
	if lookup == nil {
		panic("zendesk: SetDomainLookup called with nil; webhook upsert path would nil-deref")
	}
	s.domainLookup.Store(lookup)
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	TicketsProcessed  int
	TicketsSaved      int
	TicketsFiltered   int
	TicketsLinked     int
	CommentsProcessed int
	CommentsSaved     int
	AttachmentsSaved  int
	Errors            int
}

// TicketContext contains ticket info needed for interaction creation
type TicketContext struct {
	TicketID        pgtype.UUID
	ZendeskTicketID int64 // Zendesk-side numeric ID; needed for attachment object keys
	TicketSubject   string
	TicketStatus    string
	TicketPriority  string
	TicketTags      []string
	CompanyID       pgtype.UUID
}

// Sync syncs tickets from Zendesk using the incremental export API.
// On first sync (no cursor), it fetches all tickets from the beginning.
// On subsequent syncs, it fetches only tickets modified since the last sync.
func (s *Syncer) Sync(ctx context.Context) (*SyncResult, error) {
	s.logger.Info("starting Zendesk sync")

	// Build domain lookup. Store atomically so a concurrent webhook upsert
	// path sees a consistent pointer rather than tearing during reassignment.
	lookup, err := NewDomainLookup(ctx, s.queries, s.logger)
	if err != nil {
		return nil, fmt.Errorf("building domain lookup: %w", err)
	}
	s.domainLookup.Store(lookup)

	s.logger.Info("loaded company domains",
		"domains", lookup.DomainCount())

	// Determine start_time for the incremental API.
	// If we have a previous sync cursor, use it with a 24-hour buffer.
	// Otherwise, use start_time=0 to fetch all tickets from the beginning.
	var startTime time.Time
	cursor, err := s.queries.GetZendeskSyncCursor(ctx, "tickets")
	if err == nil && cursor.LastSyncAt.Valid {
		// Use a 24-hour buffer to catch any tickets that might have been
		// delayed in Zendesk's incremental API. The Zendesk incremental API
		// uses internal generated_timestamp, not updated_at, which can cause
		// tickets to be missed if there are timing gaps.
		startTime = cursor.LastSyncAt.Time.Add(-24 * time.Hour)
		s.logger.Info("found previous sync, using incremental mode with 24h buffer",
			"cursorTime", cursor.LastSyncAt.Time.Format(time.RFC3339),
			"queryFrom", startTime.Format(time.RFC3339))
	} else {
		s.logger.Info("no previous sync found, fetching all tickets via incremental API")
	}

	result := &SyncResult{}

	// Build user cache for requester info
	userCache := make(map[int64]*User)
	orgCache := make(map[int64]*Organization)

	// Track sync start time to save as cursor after completion
	syncStartTime := time.Now()

	var incrementalCursor int64 = 0

	for {
		s.logger.Info("fetching tickets", "cursor", incrementalCursor)

		ticketsResp, err := s.client.ListRecentTickets(ctx, startTime, incrementalCursor)
		if err != nil {
			return result, fmt.Errorf("listing tickets: %w", err)
		}

		if len(ticketsResp.Tickets) == 0 {
			break
		}

		// Collect unique user and org IDs for batch fetching
		userIDs := make(map[int64]bool)
		orgIDs := make(map[int64]bool)
		for _, ticket := range ticketsResp.Tickets {
			if ticket.RequesterID > 0 {
				userIDs[ticket.RequesterID] = true
			}
			if ticket.AssigneeID != nil && *ticket.AssigneeID > 0 {
				userIDs[*ticket.AssigneeID] = true
			}
			if ticket.OrganizationID != nil && *ticket.OrganizationID > 0 {
				orgIDs[*ticket.OrganizationID] = true
			}
		}

		// Batch fetch users we don't have cached
		var usersToFetch []int64
		for id := range userIDs {
			if _, ok := userCache[id]; !ok {
				usersToFetch = append(usersToFetch, id)
			}
		}
		if len(usersToFetch) > 0 {
			users, err := s.client.GetUsers(ctx, usersToFetch)
			if err != nil {
				s.logger.Warn("failed to fetch users", "error", err)
			} else {
				for i := range users {
					userCache[users[i].ID] = &users[i]
				}
			}
		}

		// Batch fetch orgs we don't have cached
		var orgsToFetch []int64
		for id := range orgIDs {
			if _, ok := orgCache[id]; !ok {
				orgsToFetch = append(orgsToFetch, id)
			}
		}
		if len(orgsToFetch) > 0 {
			orgs, err := s.client.GetOrganizations(ctx, orgsToFetch)
			if err != nil {
				s.logger.Warn("failed to fetch organizations", "error", err)
			} else {
				for i := range orgs {
					orgCache[orgs[i].ID] = &orgs[i]
				}
			}
		}

		// Process tickets
		for _, ticket := range ticketsResp.Tickets {
			result.TicketsProcessed++

			if err := s.processTicket(ctx, ticket, userCache, orgCache, result); err != nil {
				s.logger.Error("failed to process ticket", "id", ticket.ID, "error", err)
				result.Errors++
			}
		}

		// Check for more data
		if ticketsResp.EndOfStream {
			break
		}
		if ticketsResp.EndTime == 0 {
			break
		}
		incrementalCursor = ticketsResp.EndTime

		// Rate limiting - Zendesk has rate limits
		time.Sleep(100 * time.Millisecond)
	}

	// Update sync cursor with the time we started this sync
	err = s.queries.UpdateZendeskSyncCursor(ctx, db.UpdateZendeskSyncCursorParams{
		CursorType:    "tickets",
		LastCursor:    pgtype.Text{String: syncStartTime.Format(time.RFC3339), Valid: true},
		RecordsSynced: int64(result.TicketsSaved),
	})
	if err != nil {
		s.logger.Error("failed to update sync cursor", "error", err)
	}

	s.logger.Info("Zendesk sync complete",
		"processed", result.TicketsProcessed,
		"saved", result.TicketsSaved,
		"linked", result.TicketsLinked,
		"filtered", result.TicketsFiltered,
		"comments", result.CommentsSaved,
		"attachments", result.AttachmentsSaved,
		"errors", result.Errors)

	return result, nil
}

// processTicket processes a single ticket from the polling path. It resolves
// requester/assignee/org from the pre-populated caches, delegates the upsert
// + company-link work to UpsertTicketFromPayload, then syncs comments.
func (s *Syncer) processTicket(
	ctx context.Context,
	ticket Ticket,
	userCache map[int64]*User,
	orgCache map[int64]*Organization,
	result *SyncResult,
) error {
	// Resolve requester/assignee/org pointers from the caches. Cache misses
	// pass through as nil — UpsertTicketFromPayload treats them as best-effort.
	requester := userCache[ticket.RequesterID]

	var assignee *User
	if ticket.AssigneeID != nil {
		assignee = userCache[*ticket.AssigneeID]
	}

	var org *Organization
	if ticket.OrganizationID != nil {
		org = orgCache[*ticket.OrganizationID]
	}

	_, ticketCtx, err := s.UpsertTicketFromPayload(ctx, ticket, requester, assignee, org)
	if err != nil {
		return err
	}

	result.TicketsSaved++
	if ticketCtx.CompanyID.Valid {
		result.TicketsLinked++
		// Lookup is guaranteed installed at this point because Sync() Store()d
		// it before processTicket runs; Load() is safe here.
		if lookup := s.domainLookup.Load(); lookup != nil {
			s.logger.Debug("saved ticket",
				"id", ticket.ID,
				"subject", ticket.Subject,
				"company", lookup.GetCompanyName(ticketCtx.CompanyID))
		}
	}

	// Sync comments for this ticket
	if err := s.syncTicketComments(ctx, ticket.ID, ticketCtx, userCache, result); err != nil {
		s.logger.Warn("failed to sync comments for ticket", "ticket_id", ticket.ID, "error", err)
	}

	return nil
}

// UpsertTicketFromPayload writes a single Zendesk ticket to the database and
// resolves its company link, without doing anything else (no comment sync, no
// interaction job creation). It is the shared upsert path for both the
// polling sync and the webhook handler.
//
// The user / organization pointers are best-effort enrichment: pass nil when
// the value isn't available and the corresponding ticket columns will be
// written empty. Note that the underlying SQL only COALESCEs company_id and
// is_migration_related — all other ticket columns are written with
// EXCLUDED.* and will overwrite existing data with empty values on update.
// Callers that want to preserve prior values across partial payloads MUST
// resolve requester/assignee/org before calling.
func (s *Syncer) UpsertTicketFromPayload(
	ctx context.Context,
	ticket Ticket,
	requester *User,
	assignee *User,
	org *Organization,
) (db.UpsertZendeskTicketRow, TicketContext, error) {
	// Requester info
	var requesterEmail, requesterName string
	if requester != nil {
		requesterEmail = requester.Email
		requesterName = requester.Name
	}

	// Assignee info
	var assigneeName string
	if assignee != nil {
		assigneeName = assignee.Name
	}

	// Org info — orgID falls back to the ticket's foreign key even when we
	// don't have the org record (preserves polling-path behavior).
	var orgID, orgName string
	var orgDomains []string
	if ticket.OrganizationID != nil {
		orgID = fmt.Sprintf("%d", *ticket.OrganizationID)
	}
	if org != nil {
		orgName = org.Name
		orgDomains = org.DomainNames
	}

	// Find company by:
	// 1. Organization domains
	// 2. Requester email domain
	//
	// Load() returns nil only if neither the polling Sync() nor SetDomainLookup
	// has run yet — production wiring (cmd/api) installs one at startup, so
	// hitting nil here is a wiring bug, not an expected state. Fail loudly
	// rather than nil-deref so the caller's error path can surface it.
	lookup := s.domainLookup.Load()
	if lookup == nil {
		return db.UpsertZendeskTicketRow{}, TicketContext{}, fmt.Errorf("domain lookup not initialized; call SetDomainLookup or Sync first")
	}

	var companyID *pgtype.UUID
	if len(orgDomains) > 0 {
		companyID = lookup.FindCompanyByDomains(orgDomains)
	}
	if companyID == nil && requesterEmail != "" {
		companyID = lookup.FindCompanyByEmail(requesterEmail)
	}

	// Build ticket URL
	ticketURL := fmt.Sprintf("https://%s.zendesk.com/agent/tickets/%d", s.client.GetSubdomain(), ticket.ID)

	params := db.UpsertZendeskTicketParams{
		TicketID:         fmt.Sprintf("%d", ticket.ID),
		Subject:          pgtype.Text{String: ticket.Subject, Valid: ticket.Subject != ""},
		Description:      pgtype.Text{String: ticket.Description, Valid: ticket.Description != ""},
		Status:           ticket.Status,
		Priority:         pgtype.Text{String: ticket.Priority, Valid: ticket.Priority != ""},
		RequesterEmail:   pgtype.Text{String: requesterEmail, Valid: requesterEmail != ""},
		RequesterName:    pgtype.Text{String: requesterName, Valid: requesterName != ""},
		AssigneeName:     pgtype.Text{String: assigneeName, Valid: assigneeName != ""},
		OrganizationID:   pgtype.Text{String: orgID, Valid: orgID != ""},
		OrganizationName: pgtype.Text{String: orgName, Valid: orgName != ""},
		ZendeskCreatedAt: pgtype.Timestamptz{Time: ticket.CreatedAt, Valid: !ticket.CreatedAt.IsZero()},
		ZendeskUpdatedAt: pgtype.Timestamptz{Time: ticket.UpdatedAt, Valid: !ticket.UpdatedAt.IsZero()},
		Url:              pgtype.Text{String: ticketURL, Valid: true},
		Tags:             ticket.Tags,
	}

	if v := extractCheckboxField(ticket.CustomFields, MigrationRelatedFieldID); v != nil {
		params.IsMigrationRelated = pgtype.Bool{Bool: *v, Valid: true}
	}

	if companyID != nil {
		params.CompanyID = *companyID
	}

	savedTicket, err := s.queries.UpsertZendeskTicket(ctx, params)
	if err != nil {
		return db.UpsertZendeskTicketRow{}, TicketContext{}, fmt.Errorf("upserting ticket: %w", err)
	}

	ticketCtx := TicketContext{
		TicketID:        savedTicket.ID,
		ZendeskTicketID: ticket.ID,
		TicketSubject:   ticket.Subject,
		TicketStatus:    ticket.Status,
		TicketPriority:  ticket.Priority,
		TicketTags:      ticket.Tags,
	}
	if companyID != nil {
		ticketCtx.CompanyID = *companyID
	}

	return savedTicket, ticketCtx, nil
}

// canSkipCommentFetch returns true when our DB already has the same number
// of comments as Zendesk reports for the ticket, meaning the ticket showed
// up in the incremental cursor for a non-comment reason (status/tag/assignee
// change). The probe costs one cheap API call but saves the full O(N/100)
// pagination plus per-comment upsert/interaction-job work for quiet tickets.
// On any error, falls back to "don't skip" so a broken probe never causes
// missed data.
func (s *Syncer) canSkipCommentFetch(ctx context.Context, zendeskTicketID int64, dbTicketID pgtype.UUID) bool {
	if !dbTicketID.Valid {
		return false
	}
	dbCount, err := s.queries.CountCommentsByTicket(ctx, dbTicketID)
	if err != nil {
		s.logger.Warn("comment-count probe: DB count failed, falling back to full fetch",
			"ticket_id", zendeskTicketID, "error", err)
		return false
	}
	zdCount, err := s.client.GetTicketCommentCount(ctx, zendeskTicketID)
	if err != nil {
		s.logger.Warn("comment-count probe: Zendesk count failed, falling back to full fetch",
			"ticket_id", zendeskTicketID, "error", err)
		return false
	}
	if int64(zdCount) != dbCount {
		s.logger.Debug("comment-count probe: counts differ, fetching",
			"ticket_id", zendeskTicketID, "db_count", dbCount, "zendesk_count", zdCount)
		return false
	}
	s.logger.Debug("comment-count probe: counts match, skipping fetch",
		"ticket_id", zendeskTicketID, "count", dbCount)
	return true
}

// syncTicketComments syncs all comments for a ticket
func (s *Syncer) syncTicketComments(
	ctx context.Context,
	zendeskTicketID int64,
	ticketCtx TicketContext,
	userCache map[int64]*User,
	result *SyncResult,
) error {
	if s.canSkipCommentFetch(ctx, zendeskTicketID, ticketCtx.TicketID) {
		return nil
	}

	comments, err := s.client.GetTicketComments(ctx, zendeskTicketID)
	if err != nil {
		return fmt.Errorf("fetching comments: %w", err)
	}

	// Collect author IDs that aren't in cache
	var missingUserIDs []int64
	for _, comment := range comments {
		if _, ok := userCache[comment.AuthorID]; !ok {
			missingUserIDs = append(missingUserIDs, comment.AuthorID)
		}
	}

	// Fetch missing users
	if len(missingUserIDs) > 0 {
		users, err := s.client.GetUsers(ctx, missingUserIDs)
		if err != nil {
			s.logger.Warn("failed to fetch comment authors", "error", err)
		} else {
			for i := range users {
				userCache[users[i].ID] = &users[i]
			}
		}
	}

	for commentIdx, comment := range comments {
		result.CommentsProcessed++

		// Best-effort enrichment from the polling cache; cache miss falls
		// through as nil and UpsertCommentFromPayload writes empty fields.
		author := userCache[comment.AuthorID]

		res, err := s.UpsertCommentFromPayload(ctx, ticketCtx, comment, author, commentIdx)
		if err != nil {
			s.logger.Warn("failed to save comment", "comment_id", comment.ID, "error", err)
			continue
		}

		result.CommentsSaved++
		result.AttachmentsSaved += res.AttachmentsSaved
		result.Errors += res.AttachmentErrs
	}

	return nil
}

// UpsertCommentResult is what UpsertCommentFromPayload reports back. The
// row is always populated on success. AttachmentsSaved and AttachmentErrs
// reflect attempts against object storage and are non-zero only when the
// caller wired an attachment uploader.
type UpsertCommentResult struct {
	Row              db.UpsertZendeskCommentRow
	AttachmentsSaved int
	AttachmentErrs   int
}

// UpsertCommentFromPayload writes a single Zendesk comment to the database,
// syncs its attachments, and (when the ticket is linked to a company and the
// comment is recent) enqueues the interaction-creation pipeline. It is the
// shared per-comment path for both the polling sync and the webhook handler.
//
// Author is best-effort enrichment: pass nil when the value isn't available
// and the corresponding author_name/author_email/author_role columns are
// written invalid. The comment's own author_id is always written.
//
// Returns an UpsertCommentResult containing the saved comment row, the number
// of attachments saved, and the number of per-attachment errors encountered.
// Attachment errors and inline interaction-creation errors are
// logged-and-swallowed — only the comment upsert error surfaces, since callers
// fundamentally care about whether the comment row landed. The polling caller
// uses the returned attachment-error count to keep its SyncResult.Errors
// counter accurate; webhook callers can ignore it.
//
// commentIdx is the zero-based position of this comment within its parent
// ticket. Pass -1 to leave the column NULL — useful for webhook callers
// that don't know the position in the ticket's comment thread; the
// upsert's COALESCE will preserve any existing index.
func (s *Syncer) UpsertCommentFromPayload(
	ctx context.Context,
	ticketCtx TicketContext,
	comment Comment,
	author *User,
	commentIdx int,
) (UpsertCommentResult, error) {
	var authorName, authorEmail, authorRole string
	if author != nil {
		authorName = author.Name
		authorEmail = author.Email
		authorRole = author.Role // "end-user", "agent", or "admin" from Zendesk API
	}

	params := db.UpsertZendeskCommentParams{
		CommentID:        fmt.Sprintf("%d", comment.ID),
		TicketID:         ticketCtx.TicketID,
		AuthorID:         pgtype.Text{String: fmt.Sprintf("%d", comment.AuthorID), Valid: true},
		AuthorName:       pgtype.Text{String: authorName, Valid: authorName != ""},
		AuthorEmail:      pgtype.Text{String: authorEmail, Valid: authorEmail != ""},
		Body:             pgtype.Text{String: comment.Body, Valid: comment.Body != ""},
		HtmlBody:         pgtype.Text{String: comment.HTMLBody, Valid: comment.HTMLBody != ""},
		IsPublic:         comment.Public,
		ZendeskCreatedAt: pgtype.Timestamptz{Time: comment.CreatedAt, Valid: !comment.CreatedAt.IsZero()},
		AuthorRole:       pgtype.Text{String: authorRole, Valid: authorRole != ""},
		CommentIndex:     pgtype.Int4{Int32: int32(commentIdx), Valid: commentIdx >= 0},
	}

	savedComment, err := s.queries.UpsertZendeskComment(ctx, params)
	if err != nil {
		return UpsertCommentResult{}, fmt.Errorf("upserting comment: %w", err)
	}

	// Sync attachments for this comment (after save so we have the DB UUID).
	// Errors here are logged inside syncCommentAttachments and surface only
	// through the returned counts; we propagate both saved and errs so the
	// polling caller can keep its SyncResult counters accurate. Webhook
	// payloads carry no attachments, so the typical webhook call returns (0, 0).
	attachmentsSaved, attachmentErrs := s.syncCommentAttachments(ctx, ticketCtx.ZendeskTicketID, comment, savedComment.ID)

	// Inline interaction creation gated on (a) the ticket having a company
	// link and (b) the comment being less than a year old. Skipping stale
	// content avoids burning sentiment-analysis budget on archive material.
	commentAge := time.Since(comment.CreatedAt)
	if ticketCtx.CompanyID.Valid && commentAge <= 365*24*time.Hour {
		_, jobErr := s.queries.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
			SourceType:     "zendesk_comment",
			SourceRecordID: savedComment.ID,
			CompanyID:      ticketCtx.CompanyID,
		})
		if jobErr != nil {
			s.logger.Warn("failed to create interaction job",
				"comment_id", comment.ID,
				"error", jobErr)
		}

		// The interactionCreator is wired by NewSyncer; tests that construct
		// Syncer directly may leave it nil, in which case the job row stays
		// pending for an async worker to pick up.
		if s.interactionCreator != nil {
			commentWithCtx := CommentWithContext{
				Comment:        savedComment,
				TicketID:       ticketCtx.TicketID,
				TicketSubject:  ticketCtx.TicketSubject,
				TicketStatus:   ticketCtx.TicketStatus,
				TicketPriority: ticketCtx.TicketPriority,
				TicketTags:     ticketCtx.TicketTags,
				CompanyID:      ticketCtx.CompanyID,
			}

			if err := s.interactionCreator.CreateFromComment(ctx, s.queries, commentWithCtx); err != nil {
				s.logger.Warn("failed to create interaction for comment",
					"comment_id", comment.ID,
					"error", err)
				_ = s.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
					SourceType:     "zendesk_comment",
					SourceRecordID: savedComment.ID,
					LastError:      pgtype.Text{String: err.Error(), Valid: true},
				})
			} else {
				_ = s.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
					SourceType:     "zendesk_comment",
					SourceRecordID: savedComment.ID,
				})
			}
		}
	}

	return UpsertCommentResult{
		Row:              savedComment,
		AttachmentsSaved: attachmentsSaved,
		AttachmentErrs:   attachmentErrs,
	}, nil
}

// attachmentObjectKey returns the GCS object key for a Zendesk attachment.
func attachmentObjectKey(ticketID int64, commentID int64, attachmentID int64, fileName string) string {
	return fmt.Sprintf("zendesk/tickets/%d/comments/%d/%d-%s", ticketID, commentID, attachmentID, fileName)
}

// syncCommentAttachments downloads and uploads attachments for a single
// comment. If no attachment uploader is configured, this is a no-op.
//
// Returns the number of attachments successfully saved and the number of
// per-attachment errors. Callers (e.g. the polling SyncResult accumulator)
// add these to their own counters; this function never mutates external
// state.
func (s *Syncer) syncCommentAttachments(ctx context.Context, ticketID int64, comment Comment, commentDBID pgtype.UUID) (saved int, errs int) {
	if s.attachmentUploader == nil {
		return 0, 0
	}
	if len(comment.Attachments) == 0 {
		return 0, 0
	}
	if ticketID == 0 {
		s.logger.Warn("skipping attachment sync: zendesk ticket id is zero",
			"comment_id", comment.ID, "attachment_count", len(comment.Attachments))
		return 0, 0
	}

	for _, att := range comment.Attachments {
		key := attachmentObjectKey(ticketID, comment.ID, att.ID, att.FileName)

		contentType := att.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		// Check if already uploaded (deduplication)
		exists, err := s.attachmentUploader.Exists(ctx, key)
		if err != nil {
			s.logger.Warn("failed to check attachment existence",
				"attachment_id", att.ID, "error", err)
			// Fall through to try upload anyway
		} else if exists {
			// Already in GCS, just ensure DB metadata is saved
			s.upsertAttachmentMetadata(ctx, commentDBID, att, contentType, att.Size, key)
			saved++
			continue
		}

		data, err := s.client.DownloadAttachment(ctx, att.ContentURL)
		if err != nil {
			s.logger.Warn("failed to download attachment",
				"attachment_id", att.ID,
				"ticket_id", ticketID,
				"error", err)
			errs++
			continue
		}

		_, err = s.attachmentUploader.UploadAttachment(ctx, key, data, contentType)
		if err != nil {
			s.logger.Warn("failed to upload attachment",
				"attachment_id", att.ID,
				"ticket_id", ticketID,
				"error", err)
			errs++
			continue
		}

		// Save attachment metadata to DB
		s.upsertAttachmentMetadata(ctx, commentDBID, att, contentType, int64(len(data)), key)

		saved++
	}
	return saved, errs
}

// upsertAttachmentMetadata saves attachment metadata to the database if queries is configured.
func (s *Syncer) upsertAttachmentMetadata(ctx context.Context, commentDBID pgtype.UUID, att Attachment, contentType string, sizeBytes int64, gcsKey string) {
	if s.queries == nil {
		return
	}
	_, err := s.queries.UpsertZendeskAttachment(ctx, db.UpsertZendeskAttachmentParams{
		CommentID:           commentDBID,
		ZendeskAttachmentID: fmt.Sprintf("%d", att.ID),
		FileName:            att.FileName,
		ContentType:         contentType,
		SizeBytes:           sizeBytes,
		GcsKey:              gcsKey,
	})
	if err != nil {
		s.logger.Warn("failed to save attachment metadata",
			"attachment_id", att.ID, "error", err)
	}
}

// Sentinel values written to comments whose Zendesk author no longer exists
// (deleted user account). Without these, ListCommentsWithMissingAuthors would
// keep returning the same rows every backfill run and never make progress.
// The "(deleted)" name is visible-but-accurate in the UI; the email uses the
// RFC 6761 reserved .invalid TLD so it can never match a real address.
const (
	deletedAuthorName  = "(deleted)"
	deletedAuthorEmail = "deleted@zendesk.invalid"
)

// noEmailSentinel is written to author_email when Zendesk returned a user
// object for the author but the user simply has no email — Zendesk Talk
// callers (author_name "Caller +1 (xxx) xxx-xxxx") are the common case.
// The row would otherwise re-match ListCommentsWithMissingAuthors on every
// backfill run because author_email stays NULL. The sentinel is non-empty
// so it falls out of the WHERE filter and the loop drains cleanly.
const noEmailSentinel = "(no email)"

// BackfillCommentAuthors fetches missing author info for comments.
//
// Loop-progress invariant: every comment in the batch MUST end up in a state
// that excludes it from ListCommentsWithMissingAuthors's WHERE clause on the
// next iteration. If GetUsers returns the author, we fill in the real
// name/email. If GetUsers succeeded but the author wasn't in the response
// (deleted user), we tombstone the row with sentinel values. We only skip
// (leaving the row in the missing-authors set) when GetUsers itself errored
// — that's a transient case where the next run can retry.
func (s *Syncer) BackfillCommentAuthors(ctx context.Context) (*SyncResult, error) {
	result := &SyncResult{}
	batchSize := int32(100)

	for {
		// Get comments with missing author info
		comments, err := s.queries.ListCommentsWithMissingAuthors(ctx, batchSize)
		if err != nil {
			return result, fmt.Errorf("fetching comments: %w", err)
		}

		if len(comments) == 0 {
			break
		}

		// Collect unique author IDs
		authorIDs := make(map[int64]bool)
		for _, c := range comments {
			if c.AuthorID.Valid && c.AuthorID.String != "" {
				var authorID int64
				if _, err := fmt.Sscanf(c.AuthorID.String, "%d", &authorID); err == nil {
					authorIDs[authorID] = true
				}
			}
		}

		// Fetch users from Zendesk. getUsersOK distinguishes a positive
		// "Zendesk doesn't know this user" miss from a transient API error —
		// only the former should tombstone the row.
		var userIDs []int64
		for id := range authorIDs {
			userIDs = append(userIDs, id)
		}

		userCache := make(map[int64]*User)
		getUsersOK := true
		if len(userIDs) > 0 {
			users, err := s.client.GetUsers(ctx, userIDs)
			if err != nil {
				s.logger.Warn("failed to fetch users", "error", err)
				getUsersOK = false
			} else {
				for i := range users {
					userCache[users[i].ID] = &users[i]
				}
			}
		}

		// Update comments with author info
		batchProgress := 0
		for _, c := range comments {
			result.CommentsProcessed++

			if !c.AuthorID.Valid || c.AuthorID.String == "" {
				continue
			}

			var authorID int64
			if _, err := fmt.Sscanf(c.AuthorID.String, "%d", &authorID); err != nil {
				continue
			}

			user, ok := userCache[authorID]
			if !ok {
				if !getUsersOK {
					// Transient: GetUsers errored. Leave row alone, retry
					// next run. Without the tombstone, the row stays in
					// the missing-authors set as intended.
					result.Errors++
					continue
				}
				// Positive miss: Zendesk responded, this user isn't in
				// the response — author was deleted in Zendesk. Tombstone
				// so the row stops re-listing every run.
				if err := s.queries.UpdateCommentAuthor(ctx, db.UpdateCommentAuthorParams{
					ID:          c.ID,
					AuthorName:  pgtype.Text{String: deletedAuthorName, Valid: true},
					AuthorEmail: pgtype.Text{String: deletedAuthorEmail, Valid: true},
				}); err != nil {
					s.logger.Warn("failed to tombstone deleted-user comment", "id", c.ID, "author_id", authorID, "error", err)
					result.Errors++
					continue
				}
				batchProgress++
				result.CommentsSaved++
				s.logger.Debug("tombstoned deleted-user comment", "id", c.ID, "author_id", authorID)
				continue
			}

			// User found in Zendesk. If they have no email (Zendesk Talk
			// caller or similar email-less account), write the noEmail
			// sentinel so the row exits the missing-authors set. Without
			// this, NULL email leaves the row matching the WHERE clause
			// and the backfill loop never drains.
			emailValue := user.Email
			if emailValue == "" {
				emailValue = noEmailSentinel
			}
			err := s.queries.UpdateCommentAuthor(ctx, db.UpdateCommentAuthorParams{
				ID:          c.ID,
				AuthorName:  pgtype.Text{String: user.Name, Valid: user.Name != ""},
				AuthorEmail: pgtype.Text{String: emailValue, Valid: true},
			})
			if err != nil {
				s.logger.Warn("failed to update comment", "id", c.ID, "error", err)
				result.Errors++
				continue
			}

			batchProgress++
			result.CommentsSaved++
			s.logger.Debug("updated comment author", "id", c.ID, "author", user.Name)
		}

		// Safety check: if a whole batch produced zero updates AND GetUsers
		// succeeded, we'd be re-fetching the same rows next iteration. Break
		// out instead of looping forever — this should be unreachable given
		// the tombstone path above, but guard against future regressions.
		if batchProgress == 0 && getUsersOK {
			s.logger.Warn("BackfillCommentAuthors: batch made no progress despite successful GetUsers; breaking to avoid infinite loop",
				"batch_size", len(comments))
			break
		}
	}

	return result, nil
}

// BackfillCommentRoles fetches missing author roles for comments.
// This is needed for speaker-aware sentiment analysis which relies on
// knowing if a comment is from an "end-user" (customer) or "agent" (internal).
func (s *Syncer) BackfillCommentRoles(ctx context.Context) (*SyncResult, error) {
	result := &SyncResult{}
	batchSize := int32(100)

	for {
		// Get comments with missing author_role
		comments, err := s.queries.ListCommentsWithMissingRoles(ctx, batchSize)
		if err != nil {
			return result, fmt.Errorf("fetching comments: %w", err)
		}

		if len(comments) == 0 {
			break
		}

		// Collect unique author IDs
		authorIDs := make(map[int64]bool)
		for _, c := range comments {
			if c.AuthorID.Valid && c.AuthorID.String != "" {
				var authorID int64
				if _, err := fmt.Sscanf(c.AuthorID.String, "%d", &authorID); err == nil {
					authorIDs[authorID] = true
				}
			}
		}

		// Fetch users from Zendesk
		var userIDs []int64
		for id := range authorIDs {
			userIDs = append(userIDs, id)
		}

		userCache := make(map[int64]*User)
		if len(userIDs) > 0 {
			users, err := s.client.GetUsers(ctx, userIDs)
			if err != nil {
				s.logger.Warn("failed to fetch users", "error", err)
			} else {
				for i := range users {
					userCache[users[i].ID] = &users[i]
				}
			}
		}

		// Update comments with author role
		for _, c := range comments {
			result.CommentsProcessed++

			if !c.AuthorID.Valid || c.AuthorID.String == "" {
				// No author ID - set to unknown to avoid infinite loop
				_ = s.queries.UpdateCommentRole(ctx, db.UpdateCommentRoleParams{
					ID:         c.ID,
					AuthorRole: pgtype.Text{String: "unknown", Valid: true},
				})
				continue
			}

			var authorID int64
			if _, err := fmt.Sscanf(c.AuthorID.String, "%d", &authorID); err != nil {
				// Invalid author ID format - set to unknown
				_ = s.queries.UpdateCommentRole(ctx, db.UpdateCommentRoleParams{
					ID:         c.ID,
					AuthorRole: pgtype.Text{String: "unknown", Valid: true},
				})
				continue
			}

			user, ok := userCache[authorID]
			if !ok {
				// User not found in Zendesk (likely deleted) - set to unknown
				s.logger.Debug("user not found in Zendesk, setting role to unknown", "author_id", authorID)
				_ = s.queries.UpdateCommentRole(ctx, db.UpdateCommentRoleParams{
					ID:         c.ID,
					AuthorRole: pgtype.Text{String: "unknown", Valid: true},
				})
				result.Errors++
				continue
			}

			// Role comes from Zendesk: "end-user", "agent", or "admin"
			role := user.Role
			if role == "" {
				role = "unknown"
				s.logger.Debug("user has no role, setting to unknown", "author_id", authorID)
			}

			err := s.queries.UpdateCommentRole(ctx, db.UpdateCommentRoleParams{
				ID:         c.ID,
				AuthorRole: pgtype.Text{String: role, Valid: true},
			})
			if err != nil {
				s.logger.Warn("failed to update comment role", "id", c.ID, "error", err)
				result.Errors++
				continue
			}

			result.CommentsSaved++
			s.logger.Debug("updated comment role", "id", c.ID, "role", role)
		}
	}

	return result, nil
}
