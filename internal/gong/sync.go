package gong

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// Syncer handles syncing Gong calls to the database using a rolling window strategy
type Syncer struct {
	client             GongClient
	pool               *pgxpool.Pool
	queries            db.Querier
	logger             *slog.Logger
	domainLookup       *DomainLookup
	userCache          map[string]*User
	interactionCreator *InteractionCreator
}

// NewSyncer creates a new Gong syncer
func NewSyncer(client GongClient, pool *pgxpool.Pool, logger *slog.Logger) *Syncer {
	return &Syncer{
		client:             client,
		pool:               pool,
		queries:            db.New(pool),
		logger:             logger,
		userCache:          make(map[string]*User),
		interactionCreator: NewInteractionCreator(logger),
	}
}

// NewSyncerWithQueries creates a new Gong syncer with custom queries (for testing)
func NewSyncerWithQueries(client GongClient, pool *pgxpool.Pool, queries db.Querier, logger *slog.Logger) *Syncer {
	return &Syncer{
		client:             client,
		pool:               pool,
		queries:            queries,
		logger:             logger,
		userCache:          make(map[string]*User),
		interactionCreator: NewInteractionCreator(logger),
	}
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	CallsFound          int
	CallsProcessed      int
	CallsSaved          int
	CallsSkipped        int // Skipped because AI summary is not ready yet
	CallsAlreadySynced  int
	CallsLinked         int
	CallsUnlinked       int // Saved but no company match found
	CallsReconciled     int // Previously unlinked calls linked during reconciliation
	InteractionsCreated int // Interactions created during reconciliation backfill
	Errors              int
}

// DomainLookup maps domains to company IDs for call filtering
type DomainLookup struct {
	domainToCompany map[string]pgtype.UUID
	companyNames    map[string]string
	companyTypes    map[string]string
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
		companyKey := formatUUIDBytes(c.ID.Bytes)
		if c.Name.Valid {
			lookup.companyNames[companyKey] = c.Name.String
		}
		lookup.companyTypes[companyKey] = c.AccountType

		// Parse domains
		if c.CompanyDomains.Valid && c.CompanyDomains.String != "" {
			domains := strings.Split(c.CompanyDomains.String, ",")
			for _, domain := range domains {
				domain = strings.TrimSpace(strings.ToLower(domain))
				if domain == "" {
					continue
				}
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
	}

	return lookup, nil
}

// FindCompanyByEmail looks up a company by email domain
func (l *DomainLookup) FindCompanyByEmail(email string) *pgtype.UUID {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return nil
	}
	domain := strings.ToLower(parts[1])
	if companyID, ok := l.domainToCompany[domain]; ok {
		return &companyID
	}
	return nil
}

// GetCompanyName returns the company name for a UUID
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

// GetDomains returns a list of all domains in the lookup
func (l *DomainLookup) GetDomains() []string {
	domains := make([]string, 0, len(l.domainToCompany))
	for domain := range l.domainToCompany {
		domains = append(domains, domain)
	}
	return domains
}

// formatUUIDBytes formats UUID bytes to string
func formatUUIDBytes(bytes [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}

func emailDomain(email string) (string, bool) {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return "", false
	}
	domain := strings.ToLower(strings.TrimSpace(parts[1]))
	if domain == "" {
		return "", false
	}
	return domain, true
}

func (s *Syncer) selectCompanyFromExternalParties(parties []Party) (pgtype.UUID, string, int, string, bool) {
	return s.domainLookup.SelectCompanyFromExternalParties(parties)
}

// SelectCompanyFromExternalParties picks the company that owns the most
// external-party email domains on a Gong call (ties broken by first-encountered
// order in the parties list). Returns the chosen company ID, deciding domain,
// party count for that domain, a sample email, and ok=false if no external
// party domain matches any company.
func (l *DomainLookup) SelectCompanyFromExternalParties(parties []Party) (pgtype.UUID, string, int, string, bool) {
	if l == nil {
		return pgtype.UUID{}, "", 0, "", false
	}

	domainCounts := make(map[string]int)
	domainOrder := make([]string, 0)
	domainCompanies := make(map[string]pgtype.UUID)
	domainEmails := make(map[string]string)

	for _, party := range parties {
		if party.AffiliationType != "External" || party.EmailAddress == "" {
			continue
		}

		domain, ok := emailDomain(party.EmailAddress)
		if !ok {
			continue
		}

		companyID, ok := l.domainToCompany[domain]
		if !ok {
			continue
		}

		if _, seen := domainCounts[domain]; !seen {
			domainOrder = append(domainOrder, domain)
			domainCompanies[domain] = companyID
			domainEmails[domain] = party.EmailAddress
		}

		domainCounts[domain]++
	}

	if len(domainOrder) == 0 {
		return pgtype.UUID{}, "", 0, "", false
	}

	winner := domainOrder[0]
	maxCount := domainCounts[winner]
	for _, domain := range domainOrder[1:] {
		if domainCounts[domain] > maxCount {
			winner = domain
			maxCount = domainCounts[domain]
		}
	}

	return domainCompanies[winner], winner, maxCount, domainEmails[winner], true
}

func (s *Syncer) selectCompanyFromPartiesJSON(partiesJSON []byte) (pgtype.UUID, string, int, string, bool, error) {
	var parties []Party
	if err := json.Unmarshal(partiesJSON, &parties); err != nil {
		return pgtype.UUID{}, "", 0, "", false, fmt.Errorf("unmarshaling parties json: %w", err)
	}

	id, domain, count, email, ok := s.selectCompanyFromExternalParties(parties)
	return id, domain, count, email, ok, nil
}

// Sync performs the rolling window sync strategy
// Window: 30 minutes ago to 24 hours ago (sweet spot for AI-ready calls)
func (s *Syncer) Sync(ctx context.Context) (*SyncResult, error) {
	return s.SyncWithWindow(ctx, 30*time.Minute, 24*time.Hour)
}

// SyncWithWindow performs sync with a custom time window
// minAge: minimum age of calls to sync (to avoid calls with no AI yet)
// maxAge: maximum age of calls to sync (to avoid re-processing old calls)
func (s *Syncer) SyncWithWindow(ctx context.Context, minAge, maxAge time.Duration) (*SyncResult, error) {
	s.logger.Info("starting Gong sync with rolling window",
		"minAge", minAge.String(),
		"maxAge", maxAge.String())

	result := &SyncResult{}

	// Build domain lookup for company matching
	var err error
	s.domainLookup, err = NewDomainLookup(ctx, s.queries, s.logger)
	if err != nil {
		return nil, fmt.Errorf("building domain lookup: %w", err)
	}
	s.logger.Info("loaded company domains", "count", len(s.domainLookup.domainToCompany))

	// Calculate time window
	now := time.Now()
	toDateTime := now.Add(-minAge)   // 30 minutes ago (end of window)
	fromDateTime := now.Add(-maxAge) // 2 hours ago (start of window)

	s.logger.Info("fetching calls in window",
		"from", fromDateTime.Format(time.RFC3339),
		"to", toDateTime.Format(time.RFC3339))

	// Step 1: List all calls in the time window
	calls, err := s.listCallsInWindow(ctx, fromDateTime, toDateTime)
	if err != nil {
		return result, fmt.Errorf("listing calls: %w", err)
	}
	result.CallsFound = len(calls)
	s.logger.Info("found calls in window", "count", len(calls))

	if len(calls) == 0 {
		s.logger.Info("no calls to sync in rolling window")
	} else {
		// Step 2: Filter out already processed calls
		processedIDs, err := s.getProcessedCallIDs(ctx, fromDateTime)
		if err != nil {
			s.logger.Warn("failed to get processed call IDs", "error", err)
			processedIDs = make(map[string]bool)
		}

		var candidateCallIDs []string
		for _, call := range calls {
			if processedIDs[call.ID] {
				result.CallsAlreadySynced++
				continue
			}
			candidateCallIDs = append(candidateCallIDs, call.ID)
		}

		s.logger.Info("filtered candidates",
			"candidates", len(candidateCallIDs),
			"alreadySynced", result.CallsAlreadySynced)

		if len(candidateCallIDs) == 0 {
			s.logger.Info("all calls in rolling window already synced")
		} else {
			// Step 3: Fetch extensive data for candidates (in batches)
			// Each batch is processed in a transaction with savepoints for individual calls
			const batchSize = 50
			for i := 0; i < len(candidateCallIDs); i += batchSize {
				end := i + batchSize
				if end > len(candidateCallIDs) {
					end = len(candidateCallIDs)
				}
				batch := candidateCallIDs[i:end]

				s.logger.Info("fetching extensive data for batch",
					"batch", i/batchSize+1,
					"size", len(batch))

				extensiveCalls, err := s.fetchExtensiveCalls(ctx, batch)
				if err != nil {
					s.logger.Error("failed to fetch extensive calls", "error", err)
					result.Errors++
					continue
				}

				// Fetch transcripts for this batch
				transcripts, err := s.fetchTranscripts(ctx, batch)
				if err != nil {
					s.logger.Warn("failed to fetch transcripts", "error", err)
					transcripts = make(map[string][]TranscriptSegment)
				}

				// Process batch within a transaction with savepoints
				if err := s.processBatchWithSavepoints(ctx, extensiveCalls, transcripts, result); err != nil {
					s.logger.Error("batch transaction failed", "error", err)
					// Continue with next batch - don't fail entire sync
				}
			}

			// Update sync cursor
			if err := s.updateSyncCursor(ctx, result.CallsSaved); err != nil {
				s.logger.Error("failed to update sync cursor", "error", err)
			}
		}
	}

	reconciled, interactionsCreated, err := s.reconcileUnlinkedCalls(ctx)
	if err != nil {
		s.logger.Error("reconciliation failed", "error", err)
		result.Errors++
	} else {
		result.CallsReconciled += reconciled
		result.InteractionsCreated += interactionsCreated
	}

	s.logger.Info("Gong sync complete",
		"found", result.CallsFound,
		"processed", result.CallsProcessed,
		"saved", result.CallsSaved,
		"skipped", result.CallsSkipped,
		"alreadySynced", result.CallsAlreadySynced,
		"linked", result.CallsLinked,
		"unlinked", result.CallsUnlinked,
		"reconciled", result.CallsReconciled,
		"interactionsCreated", result.InteractionsCreated,
		"errors", result.Errors)

	return result, nil
}

// listCallsInWindow fetches all calls within the time window
func (s *Syncer) listCallsInWindow(ctx context.Context, from, to time.Time) ([]Call, error) {
	var allCalls []Call
	cursor := ""

	for {
		resp, err := s.client.ListCalls(ctx, from, to, cursor)
		if err != nil {
			// Gong API returns 404 with "No calls found" when there are no calls in the window
			// This is a normal condition, not an error
			if strings.Contains(err.Error(), "No calls found") {
				return []Call{}, nil
			}
			return nil, err
		}

		allCalls = append(allCalls, resp.Calls...)

		if resp.Records == nil || resp.Records.Cursor == "" {
			break
		}
		cursor = resp.Records.Cursor
	}

	return allCalls, nil
}

// getProcessedCallIDs returns a set of call IDs that have already been synced
func (s *Syncer) getProcessedCallIDs(ctx context.Context, since time.Time) (map[string]bool, error) {
	ids, err := s.queries.ListProcessedGongCallIDs(ctx, pgtype.Timestamptz{
		Time:  since,
		Valid: true,
	})
	if err != nil {
		return nil, err
	}

	result := make(map[string]bool, len(ids))
	for _, id := range ids {
		result[id] = true
	}
	return result, nil
}

// fetchTranscripts fetches transcripts for a list of call IDs
func (s *Syncer) fetchTranscripts(ctx context.Context, callIDs []string) (map[string][]TranscriptSegment, error) {
	result := make(map[string][]TranscriptSegment)

	resp, err := s.client.GetTranscripts(ctx, callIDs)
	if err != nil {
		return nil, err
	}

	for _, ct := range resp.CallTranscripts {
		result[ct.CallID] = ct.Transcript
	}

	s.logger.Debug("fetched transcripts", "count", len(result))
	return result, nil
}

// fetchExtensiveCalls fetches detailed call data for a list of call IDs
func (s *Syncer) fetchExtensiveCalls(ctx context.Context, callIDs []string) ([]ExtensiveCall, error) {
	var allCalls []ExtensiveCall
	cursor := ""

	for {
		resp, err := s.client.GetExtensiveCalls(ctx, callIDs, cursor)
		if err != nil {
			return nil, err
		}

		allCalls = append(allCalls, resp.Calls...)

		if resp.Records == nil || resp.Records.Cursor == "" {
			break
		}
		cursor = resp.Records.Cursor
	}

	return allCalls, nil
}

// updateSyncCursor updates the sync cursor for Gong calls
func (s *Syncer) updateSyncCursor(ctx context.Context, recordsSynced int) error {
	return s.queries.UpdateGongCallSyncCursor(ctx, db.UpdateGongCallSyncCursorParams{
		LastModifiedCursor: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		RecordsSynced:      int64(recordsSynced),
	})
}

func (s *Syncer) reconcileUnlinkedCalls(ctx context.Context) (int, int, error) {
	if s.domainLookup == nil {
		return 0, 0, nil
	}

	calls, err := s.queries.ListGongCallsWithoutCompanyID(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("listing unlinked gong calls: %w", err)
	}
	if len(calls) == 0 {
		s.logger.Debug("no unlinked calls found for reconciliation")
		return 0, 0, nil
	}

	s.logger.Info("reconciling unlinked calls", "count", len(calls))

	reconciled := 0
	var oldestReconciledStartedAt *time.Time

	for _, call := range calls {
		companyID, domain, domainCount, email, ok, err := s.selectCompanyFromPartiesJSON(call.Parties)
		if err != nil {
			s.logger.Warn("failed to parse parties JSON for unlinked call",
				"gongCallID", call.GongCallID,
				"error", err)
			continue
		}
		if !ok {
			continue
		}

		if err := s.queries.LinkGongCallToCompany(ctx, db.LinkGongCallToCompanyParams{
			ID:        call.ID,
			CompanyID: companyID,
		}); err != nil {
			s.logger.Warn("failed to link unlinked call to company",
				"gongCallID", call.GongCallID,
				"error", err)
			continue
		}

		reconciled++
		if call.StartedAt.Valid {
			if oldestReconciledStartedAt == nil || call.StartedAt.Time.Before(*oldestReconciledStartedAt) {
				startedAt := call.StartedAt.Time
				oldestReconciledStartedAt = &startedAt
			}
		}

		s.logger.Info("reconciled unlinked call",
			"gongCallID", call.GongCallID,
			"company", s.domainLookup.GetCompanyName(companyID),
			"domain", domain,
			"domainCount", domainCount,
			"email", email)
	}

	if reconciled == 0 {
		return 0, 0, nil
	}

	backfillSince := oldestReconciledStartedAt
	backfillResult, err := ai.NewBackfillEngine(s.pool, s.logger).Backfill(ctx, interactions.BackfillOptions{
		Since:       backfillSince,
		SourceTypes: []interactions.SourceType{interactions.SourceTypeGongCall},
		BatchSize:   100,
	})
	if err != nil {
		return reconciled, 0, fmt.Errorf("running gong interaction backfill after reconciliation: %w", err)
	}

	interactionsCreated := 0
	if sourceResult, ok := backfillResult.SourceResults[interactions.SourceTypeGongCall]; ok {
		interactionsCreated = sourceResult.InteractionsCreated
	}

	s.logger.Info("reconciliation complete",
		"reconciled", reconciled,
		"interactionsCreated", interactionsCreated)

	return reconciled, interactionsCreated, nil
}

// processBatchWithSavepoints processes a batch of calls within a transaction
// using savepoints to allow individual call failures without losing the entire batch
func (s *Syncer) processBatchWithSavepoints(ctx context.Context, calls []ExtensiveCall, transcripts map[string][]TranscriptSegment, result *SyncResult) error {
	// Start a transaction for this batch
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning batch transaction: %w", err)
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	qtx := db.New(tx)
	savepointCount := 0
	batchSaved := 0

	for _, call := range calls {
		result.CallsProcessed++

		// Check if AI is ready (brief field is present)
		if call.Content == nil || call.Content.Brief == "" {
			s.logger.Debug("skipping call - no AI summary yet",
				"id", call.MetaData.ID,
				"title", call.MetaData.Title)
			result.CallsSkipped++
			continue
		}

		// Get transcript for this call
		transcript := transcripts[call.MetaData.ID]

		// Create a savepoint for this call
		savepointCount++
		savepointName := fmt.Sprintf("call_%d", savepointCount)
		if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
			s.logger.Error("failed to create savepoint", "error", err)
			result.Errors++
			continue
		}

		// Save the call using transaction-bound queries
		saved, err := s.saveCallTx(ctx, qtx, call, transcript, result)
		if err != nil {
			s.logger.Error("failed to save call, rolling back to savepoint",
				"id", call.MetaData.ID,
				"error", err)

			// Rollback to savepoint - allows other calls in batch to succeed
			if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+savepointName); rbErr != nil {
				s.logger.Error("failed to rollback to savepoint", "savepoint", savepointName, "error", rbErr)
			}
			result.Errors++
			continue
		}

		// Release savepoint after successful save or skip
		if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+savepointName); err != nil {
			s.logger.Warn("failed to release savepoint", "savepoint", savepointName, "error", err)
		}

		if saved {
			batchSaved++
			result.CallsSaved++
		}
	}

	// Commit the batch transaction if we saved at least one call
	if batchSaved > 0 {
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("committing batch transaction: %w", err)
		}
		tx = nil // Prevent defer rollback
		s.logger.Info("batch committed successfully", "saved", batchSaved)
	} else {
		// No calls saved - rollback the empty transaction
		_ = tx.Rollback(ctx)
		tx = nil
	}

	return nil
}

// saveCallTx saves a call to the database using a transaction-bound queries object
func (s *Syncer) saveCallTx(ctx context.Context, qtx *db.Queries, call ExtensiveCall, transcript []TranscriptSegment, result *SyncResult) (bool, error) {
	// Find primary user email
	var primaryUserEmail, primaryUserName string
	for _, party := range call.Parties {
		if party.UserID == call.MetaData.PrimaryUserID {
			primaryUserEmail = party.EmailAddress
			primaryUserName = party.Name
			break
		}
	}

	// Try to find company from external participants
	var companyID pgtype.UUID
	if selectedID, domain, count, email, ok := s.selectCompanyFromExternalParties(call.Parties); ok {
		companyID = selectedID
		result.CallsLinked++
		s.logger.Debug("linked call to company",
			"callID", call.MetaData.ID,
			"company", s.domainLookup.GetCompanyName(selectedID),
			"domain", domain,
			"domainCount", count,
			"email", email)
	} else {
		s.logger.Debug("saving call without company link",
			"callID", call.MetaData.ID,
			"title", call.MetaData.Title)
		result.CallsUnlinked++
	}

	// Extract highlights as strings
	var highlights []string
	if call.Content != nil {
		for _, h := range call.Content.Highlights {
			highlights = append(highlights, h.Text)
		}
	}

	// Marshal outline, action items, parties, and transcript as JSON
	var outlineJSON, actionItemsJSON, partiesJSON, transcriptJSON []byte
	var err error
	if call.Content != nil && len(call.Content.Outline) > 0 {
		outlineJSON, err = json.Marshal(call.Content.Outline)
		if err != nil {
			s.logger.Error("failed to marshal call outline", "callId", call.MetaData.ID, "error", err)
			outlineJSON = []byte("null")
		}
	}
	if call.Content != nil && call.Content.PointsOfInterest != nil && len(call.Content.PointsOfInterest.ActionItems) > 0 {
		actionItemsJSON, err = json.Marshal(call.Content.PointsOfInterest.ActionItems)
		if err != nil {
			s.logger.Error("failed to marshal action items", "callId", call.MetaData.ID, "error", err)
			actionItemsJSON = []byte("null")
		}
	}
	if len(call.Parties) > 0 {
		partiesJSON, err = json.Marshal(call.Parties)
		if err != nil {
			s.logger.Error("failed to marshal parties", "callId", call.MetaData.ID, "error", err)
			partiesJSON = []byte("null")
		}
	}
	if len(transcript) > 0 {
		transcriptJSON, err = json.Marshal(transcript)
		if err != nil {
			s.logger.Error("failed to marshal transcript", "callId", call.MetaData.ID, "error", err)
			transcriptJSON = []byte("null")
		}
	}

	// Marshal raw response
	rawJSON, err := json.Marshal(call)
	if err != nil {
		s.logger.Error("failed to marshal raw call response", "callId", call.MetaData.ID, "error", err)
		rawJSON = []byte("null")
	}

	// Parse started time
	var startedAt pgtype.Timestamptz
	if call.MetaData.Started != nil {
		startedAt = pgtype.Timestamptz{Time: *call.MetaData.Started, Valid: true}
	}

	// Build brief text
	brief := ""
	if call.Content != nil {
		brief = call.Content.Brief
	}

	params := db.UpsertGongCallParams{
		GongCallID:       call.MetaData.ID,
		Title:            pgtype.Text{String: call.MetaData.Title, Valid: call.MetaData.Title != ""},
		StartedAt:        startedAt,
		DurationSeconds:  pgtype.Int4{Int32: int32(call.MetaData.Duration), Valid: true},
		Direction:        pgtype.Text{String: call.MetaData.Direction, Valid: call.MetaData.Direction != ""},
		Scope:            pgtype.Text{String: call.MetaData.Scope, Valid: call.MetaData.Scope != ""},
		Media:            pgtype.Text{String: call.MetaData.Media, Valid: call.MetaData.Media != ""},
		Language:         pgtype.Text{String: call.MetaData.Language, Valid: call.MetaData.Language != ""},
		Url:              pgtype.Text{String: call.MetaData.URL, Valid: call.MetaData.URL != ""},
		Brief:            pgtype.Text{String: brief, Valid: brief != ""},
		Highlights:       highlights,
		Outline:          outlineJSON,
		ActionItems:      actionItemsJSON,
		PrimaryUserID:    pgtype.Text{String: call.MetaData.PrimaryUserID, Valid: call.MetaData.PrimaryUserID != ""},
		PrimaryUserEmail: pgtype.Text{String: primaryUserEmail, Valid: primaryUserEmail != ""},
		PrimaryUserName:  pgtype.Text{String: primaryUserName, Valid: primaryUserName != ""},
		Parties:          partiesJSON,
		CompanyID:        companyID,
		Raw:              rawJSON,
		Transcript:       transcriptJSON,
	}

	savedCall, err := qtx.UpsertGongCall(ctx, params)
	if err != nil {
		return false, fmt.Errorf("upserting call: %w", err)
	}

	// Save participants using transaction-bound queries
	var participantErrors []error
	var savedParticipants []db.GongCallParticipant
	for _, party := range call.Parties {
		participant, err := s.saveParticipantTx(ctx, qtx, savedCall.ID, party, companyID)
		if err != nil {
			s.logger.Error("failed to save participant",
				"callID", call.MetaData.ID,
				"partyID", party.ID,
				"error", err)
			participantErrors = append(participantErrors, err)
		} else {
			savedParticipants = append(savedParticipants, participant)
		}
	}

	// Fail the call save if any participants failed to save
	if len(participantErrors) > 0 {
		return false, fmt.Errorf("failed to save %d participants for call %s", len(participantErrors), call.MetaData.ID)
	}

	// Create interaction and chunks inline (only if company is linked)
	if savedCall.CompanyID.Valid {
		// Create job first (ensures we can retry if inline creation fails).
		// Any write error here must fail this call so caller can rollback to savepoint.
		_, jobErr := qtx.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
			SourceType:     "gong_call",
			SourceRecordID: savedCall.ID,
			CompanyID:      savedCall.CompanyID,
		})
		if jobErr != nil {
			return false, fmt.Errorf("create interaction job: %w", jobErr)
		}

		// Try inline creation with participants for affiliation-aware chunking.
		// Propagate failure so transaction stays healthy via savepoint rollback.
		if err := s.interactionCreator.CreateFromCall(ctx, qtx, savedCall, transcript, savedParticipants); err != nil {
			return false, fmt.Errorf("create interaction from call: %w", err)
		} else {
			// Mark job as completed
			if cerr := qtx.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
				SourceType:     "gong_call",
				SourceRecordID: savedCall.ID,
			}); cerr != nil {
				return false, fmt.Errorf("complete interaction job: %w", cerr)
			}
		}
	}

	s.logger.Debug("saved call",
		"id", call.MetaData.ID,
		"title", call.MetaData.Title,
		"duration", call.MetaData.Duration,
		"participants", len(call.Parties))

	return true, nil
}

// saveParticipantTx saves a call participant using a transaction-bound queries object
// Returns the saved participant for use in affiliation-aware chunking
func (s *Syncer) saveParticipantTx(ctx context.Context, qtx *db.Queries, callID pgtype.UUID, party Party, companyID pgtype.UUID) (db.GongCallParticipant, error) {
	// Try to find matching end user by email
	var endUserID pgtype.UUID

	if party.EmailAddress != "" {
		// First try to find by email and company (more specific)
		if companyID.Valid {
			endUser, err := qtx.GetEndUserByEmailAndCompany(ctx, db.GetEndUserByEmailAndCompanyParams{
				Lower:     party.EmailAddress,
				CompanyID: companyID,
			})
			if err == nil {
				endUserID = endUser.ID
				s.logger.Debug("matched participant to end user",
					"email", party.EmailAddress,
					"endUserID", formatUUIDBytes(endUser.ID.Bytes))
			}
		}

		// If no match with company, try just by email
		if !endUserID.Valid {
			endUser, err := qtx.GetEndUserByEmail(ctx, party.EmailAddress)
			if err == nil {
				endUserID = endUser.ID
				s.logger.Debug("matched participant to end user (by email only)",
					"email", party.EmailAddress,
					"endUserID", formatUUIDBytes(endUser.ID.Bytes))
			}
		}
	}

	return qtx.UpsertGongCallParticipant(ctx, db.UpsertGongCallParticipantParams{
		GongCallID:  callID,
		GongPartyID: party.ID,
		SpeakerID:   pgtype.Text{String: party.SpeakerID, Valid: party.SpeakerID != ""},
		Email:       pgtype.Text{String: party.EmailAddress, Valid: party.EmailAddress != ""},
		Name:        pgtype.Text{String: party.Name, Valid: party.Name != ""},
		Title:       pgtype.Text{String: party.Title, Valid: party.Title != ""},
		Affiliation: pgtype.Text{String: party.AffiliationType, Valid: party.AffiliationType != ""},
		EndUserID:   endUserID,
	})
}
