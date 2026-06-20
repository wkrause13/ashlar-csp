package summarizers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/gong"
)

// relativeDueDatePattern matches duration strings like "3 days", "1 week", "2 weeks", "1 month"
var relativeDueDatePattern = regexp.MustCompile(`(?i)^(\d+)\s*(day|days|week|weeks|month|months)$`)

// parseRelativeDueDate converts a relative duration string to an absolute date
// based on the reference date (typically the call date). Returns an invalid
// Timestamptz if parsing fails or the input is empty.
// Examples: "3 days", "1 week", "2 weeks", "1 month"
func parseRelativeDueDate(dueDate string, referenceDate time.Time) pgtype.Timestamptz {
	if dueDate == "" {
		return pgtype.Timestamptz{Valid: false}
	}

	// Normalize input
	dueDate = strings.TrimSpace(strings.ToLower(dueDate))

	matches := relativeDueDatePattern.FindStringSubmatch(dueDate)
	if len(matches) != 3 {
		return pgtype.Timestamptz{Valid: false}
	}

	count, err := strconv.Atoi(matches[1])
	if err != nil || count < 0 {
		return pgtype.Timestamptz{Valid: false}
	}

	unit := matches[2]
	var finalDate time.Time

	switch unit {
	case "day", "days":
		finalDate = referenceDate.AddDate(0, 0, count)
	case "week", "weeks":
		finalDate = referenceDate.AddDate(0, 0, count*7)
	case "month", "months":
		finalDate = referenceDate.AddDate(0, count, 0)
	default:
		return pgtype.Timestamptz{Valid: false}
	}

	return pgtype.Timestamptz{
		Time:  finalDate,
		Valid: true,
	}
}

// SummaryBackfillEngine generates AI summaries for existing Gong calls
type SummaryBackfillEngine struct {
	pool       *pgxpool.Pool
	queries    db.Querier
	summarizer TranscriptSummarizer
	extractor  *ActionItemExtractor
	logger     *slog.Logger
}

// NewSummaryBackfillEngine creates a new backfill engine
func NewSummaryBackfillEngine(
	pool *pgxpool.Pool,
	summarizer TranscriptSummarizer,
	extractor *ActionItemExtractor,
	logger *slog.Logger,
) *SummaryBackfillEngine {
	return &SummaryBackfillEngine{
		pool:       pool,
		queries:    db.New(pool),
		summarizer: summarizer,
		extractor:  extractor,
		logger:     logger,
	}
}

// BackfillOptions configures the backfill
type BackfillOptions struct {
	// BatchSize is the number of calls to process per batch
	BatchSize int
	// CompanyID filters to a specific company (empty/invalid UUID for all)
	CompanyID pgtype.UUID
	// OnlyMissing only processes calls without ai_summary
	OnlyMissing bool
	// CreateTasks enables creation of tasks from action items
	CreateTasks bool
	// TasksOnly only creates tasks from existing summaries, skips summarization
	TasksOnly bool
	// LinkCalls links Gong calls to companies before processing
	LinkCalls bool
	// Since filters to calls started after this time (optional)
	Since pgtype.Timestamptz
}

// BackfillResult tracks progress
type BackfillResult struct {
	CallsProcessed     int
	SummariesGenerated int
	TasksCreated       int
	CallsLinked        int
	Errors             int
	Skipped            int
	Duration           time.Duration
}

// Run executes the backfill
func (b *SummaryBackfillEngine) Run(ctx context.Context, opts BackfillOptions) (*BackfillResult, error) {
	startTime := time.Now()
	result := &BackfillResult{}

	batchSize := opts.BatchSize
	if batchSize == 0 {
		batchSize = 50
	}

	// Link Gong calls to companies if requested
	if opts.LinkCalls {
		linked, err := b.linkCallsToCompanies(ctx)
		if err != nil {
			b.logger.Warn("failed to link calls to companies", "error", err)
		} else {
			result.CallsLinked = linked
			b.logger.Info("linked calls to companies", "count", linked)
		}
	}

	// Get total count for logging
	totalCount, err := b.queries.CountGongCallsForAISummarization(ctx, db.CountGongCallsForAISummarizationParams{
		CompanyID:   opts.CompanyID,
		OnlyMissing: opts.OnlyMissing,
		Since:       opts.Since,
	})
	if err != nil {
		b.logger.Warn("failed to get count for backfill", "error", err)
	} else {
		b.logger.Info("starting AI summary backfill",
			"totalCalls", totalCount,
			"batchSize", batchSize,
			"onlyMissing", opts.OnlyMissing,
			"since", opts.Since.Time)
	}

	offset := 0
	batchNum := 0
	for {
		batchNum++

		// Fetch batch of calls with transcripts
		calls, err := b.queries.ListGongCallsForAISummarization(ctx, db.ListGongCallsForAISummarizationParams{
			CompanyID:   opts.CompanyID,
			OnlyMissing: opts.OnlyMissing,
			Since:       opts.Since,
			Limit:       int32(batchSize), // #nosec G115 -- batchSize is controlled internally
			Offset:      int32(offset),    // #nosec G115 -- offset is controlled internally
		})
		if err != nil {
			return result, fmt.Errorf("fetching calls: %w", err)
		}

		if len(calls) == 0 {
			break
		}

		b.logger.Info("processing batch",
			"batch", batchNum,
			"size", len(calls),
			"offset", offset)

		// Process batch with savepoints
		if err := b.processBatch(ctx, calls, result, opts); err != nil {
			// Don't log error if context was canceled (user interrupt)
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				result.Duration = time.Since(startTime)
				return result, err
			}
			b.logger.Error("batch processing failed", "batch", batchNum, "error", err)
		}

		// Check if we've processed all records
		if len(calls) < batchSize {
			break
		}

		offset += batchSize

		// Check for context cancellation
		select {
		case <-ctx.Done():
			b.logger.Warn("backfill canceled",
				"processed", result.CallsProcessed,
				"generated", result.SummariesGenerated)
			result.Duration = time.Since(startTime)
			return result, ctx.Err()
		default:
		}
	}

	result.Duration = time.Since(startTime)

	b.logger.Info("AI summary backfill complete",
		"processed", result.CallsProcessed,
		"generated", result.SummariesGenerated,
		"errors", result.Errors,
		"skipped", result.Skipped,
		"duration", result.Duration)

	return result, nil
}

// processBatch processes a batch with savepoints
func (b *SummaryBackfillEngine) processBatch(
	ctx context.Context,
	calls []db.ListGongCallsForAISummarizationRow,
	result *BackfillResult,
	opts BackfillOptions,
) error {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := db.New(tx)

	for i, call := range calls {
		result.CallsProcessed++

		// Create savepoint
		sp := fmt.Sprintf("sp_%d", i)
		if _, err := tx.Exec(ctx, "SAVEPOINT "+sp); err != nil {
			b.logger.Error("failed to create savepoint", "error", err)
			result.Errors++
			continue
		}

		// Generate summary
		if err := b.processOne(ctx, qtx, call, result, opts); err != nil {
			b.logger.Warn("failed to summarize call",
				"gong_call_id", call.GongCallID,
				"error", err)
			if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+sp); rbErr != nil {
				b.logger.Error("failed to rollback savepoint", "error", rbErr)
			}
			result.Errors++
			continue
		}

		if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+sp); err != nil {
			b.logger.Warn("failed to release savepoint", "error", err)
		}
	}

	return tx.Commit(ctx)
}

// processOne generates summary for a single call
func (b *SummaryBackfillEngine) processOne(
	ctx context.Context,
	qtx *db.Queries,
	call db.ListGongCallsForAISummarizationRow,
	result *BackfillResult,
	opts BackfillOptions,
) error {
	var summary string

	// TasksOnly mode: use existing summary without regenerating
	if opts.TasksOnly {
		if !call.AiSummary.Valid || call.AiSummary.String == "" {
			result.Skipped++
			return nil
		}
		summary = call.AiSummary.String
		b.logger.Debug("using existing summary for task creation",
			"gong_call_id", call.GongCallID,
			"summaryLength", len(summary))
	} else {
		// Normal mode: skip if no transcript
		if len(call.Transcript) == 0 {
			result.Skipped++
			return nil
		}

		// Parse transcript JSONB
		var segments []TranscriptSegment
		if err := json.Unmarshal(call.Transcript, &segments); err != nil {
			return fmt.Errorf("parsing transcript: %w", err)
		}

		// Build full transcript text
		transcript := BuildTranscriptText(segments)
		if transcript == "" {
			result.Skipped++
			return nil
		}

		// Build metadata
		metadata := CallMetadata{
			Title:            call.Title.String,
			DurationSecs:     int(call.DurationSeconds.Int32),
			Direction:        call.Direction.String,
			PrimaryUser:      call.PrimaryUserName.String,
			ParticipantCount: countParticipants(call.Parties),
			StartedAt:        call.StartedAt.Time,
		}

		b.logger.Info("summarizing call",
			"gong_call_id", call.GongCallID,
			"title", call.Title.String,
			"transcriptLength", len(transcript),
			"progress", fmt.Sprintf("%d/%d", result.CallsProcessed, result.CallsProcessed+1))

		// Generate summary with Claude (with 5 minute timeout)
		summarizeCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()

		var err error
		summary, err = b.summarizer.SummarizeTranscript(summarizeCtx, SummarizeRequest{
			Transcript:   transcript,
			CallMetadata: metadata,
		})
		if err != nil {
			// If Claude fails, use Gong's brief as fallback
			if call.Brief.Valid && call.Brief.String != "" {
				summary = formatBriefAsFallback(call.Brief.String)
				b.logger.Warn("claude failed, using Gong brief as fallback",
					"gong_call_id", call.GongCallID,
					"error", err)
			} else {
				return fmt.Errorf("summarization failed and no brief available: %w", err)
			}
		}

		// Update gong_calls with ai_summary
		if err := qtx.UpdateGongCallAISummary(ctx, db.UpdateGongCallAISummaryParams{
			ID:        call.ID,
			AiSummary: pgtype.Text{String: summary, Valid: true},
		}); err != nil {
			return fmt.Errorf("updating ai_summary: %w", err)
		}

		result.SummariesGenerated++
		b.logger.Info("generated AI summary",
			"gong_call_id", call.GongCallID,
			"summaryLength", len(summary))
	}

	// Create tasks from action items if enabled
	if opts.CreateTasks || opts.TasksOnly {
		if call.CompanyID.Valid {
			tasksCreated := b.createTasksFromSummary(ctx, qtx, call, summary)
			result.TasksCreated += tasksCreated
		} else {
			b.logger.Warn("skipping task creation for call without company_id",
				"gong_call_id", call.GongCallID)
		}
	}

	return nil
}

// createTasksFromSummary extracts action items from the summary and creates tasks
func (b *SummaryBackfillEngine) createTasksFromSummary(
	ctx context.Context,
	qtx *db.Queries,
	call db.ListGongCallsForAISummarizationRow,
	summary string,
) int {
	var actionItems []ActionItem
	var err error

	// Extract action items from the summary
	if b.extractor != nil {
		actionItems, err = b.extractor.ExtractFromSummary(ctx, summary)
		if err != nil {
			b.logger.Warn("schema-based action item extraction failed, using fallback", "error", err)
			actionItems = ExtractActionItemsFromSummary(summary)
		}
	} else {
		actionItems = ExtractActionItemsFromSummary(summary)
	}

	if len(actionItems) == 0 {
		return 0
	}

	b.logger.Info("extracted action items",
		"gong_call_id", call.GongCallID,
		"count", len(actionItems))

	// Load internal participants from this specific call for assignee matching
	// This is more reliable than matching against all users since we have
	// the actual participant emails from the Gong call record
	participants, err := qtx.ListInternalParticipantsByGongCall(ctx, call.ID)
	if err != nil {
		b.logger.Warn("failed to load participants for assignee matching", "error", err)
		participants = nil
	}

	// Fallback: load all internal users if no participants found
	var users []db.ListInternalUserNamesRow
	if len(participants) == 0 {
		users, err = qtx.ListInternalUserNames(ctx)
		if err != nil {
			b.logger.Warn("failed to load users for assignee matching", "error", err)
		}
	}

	tasksCreated := 0
	for i, item := range actionItems {
		// Generate unique source_id: gong_call_id + index
		sourceID := fmt.Sprintf("%s:%d", call.GongCallID, i)

		// Build description with context including Gong call link
		var description string
		if call.Url.Valid && call.Url.String != "" {
			description = fmt.Sprintf("From Gong call: [%s](%s)\n\n%s",
				call.Title.String, call.Url.String, item.Description)
		} else {
			description = fmt.Sprintf("From Gong call: %s\n\n%s",
				call.Title.String, item.Description)
		}

		// Determine assignee based on action item type
		var assignee pgtype.Text
		var externalAssignee pgtype.Text

		if item.Assignee != "" {
			if item.Type == "external" {
				// External action items are for customer contacts
				// Store the assignee name directly in external_assignee field
				externalAssignee = pgtype.Text{String: item.Assignee, Valid: true}
				b.logger.Debug("set external assignee",
					"assignee_name", item.Assignee,
					"type", item.Type)
			} else {
				// Internal action items - match against call participants (preferred)
				// then fall back to matching against all users
				matchedEmail := matchAssigneeToParticipant(item.Assignee, participants)
				if matchedEmail != "" {
					assignee = pgtype.Text{String: matchedEmail, Valid: true}
					b.logger.Debug("matched assignee to call participant",
						"assignee_name", item.Assignee,
						"matched_email", matchedEmail)
				} else if len(users) > 0 {
					// Fallback: Match against all users
					matchedEmail = matchAssigneeToUser(item.Assignee, users)
					if matchedEmail != "" {
						assignee = pgtype.Text{String: matchedEmail, Valid: true}
						b.logger.Debug("matched assignee to user (fallback)",
							"assignee_name", item.Assignee,
							"matched_email", matchedEmail)
					}
				}
				// If no match found, store the raw assignee name
				// This preserves the name for display in the UI and future matching
				if !assignee.Valid && item.Assignee != "" {
					assignee = pgtype.Text{String: item.Assignee, Valid: true}
					b.logger.Debug("stored raw assignee name (no email match found)",
						"assignee_name", item.Assignee,
						"participants_count", len(participants))
				}
			}
		}

		// Build tags for visual distinction
		tags := []string{"gong-ai"}
		if item.Type == "internal" {
			tags = append(tags, "internal")
		} else {
			tags = append(tags, "external")
		}

		// Calculate due date from relative duration string
		var dueDate pgtype.Timestamptz
		if item.DueDate != "" && call.StartedAt.Valid {
			dueDate = parseRelativeDueDate(item.DueDate, call.StartedAt.Time)
			if !dueDate.Valid {
				b.logger.Warn("failed to parse AI-inferred due_date, storing NULL",
					"due_date_string", item.DueDate,
					"gong_call_id", call.GongCallID,
					"action_item", item.Description)
			}
		}

		// Create the task
		_, err := qtx.CreateTaskFromGong(ctx, db.CreateTaskFromGongParams{
			SourceID:         sourceID,
			CompanyID:        call.CompanyID,
			Action:           pgtype.Text{String: item.Description, Valid: true},
			Description:      pgtype.Text{String: description, Valid: true},
			Priority:         pgtype.Text{String: item.Priority, Valid: true},
			DueDate:          dueDate,
			OwnerSourceID:    assignee,
			ExternalAssignee: externalAssignee,
			Tags:             tags,
		})
		if err != nil {
			b.logger.Warn("failed to create task from action item",
				"gong_call_id", call.GongCallID,
				"action_item", item.Description,
				"error", err)
			continue
		}

		tasksCreated++
		var dueDateAbsolute any
		if dueDate.Valid {
			dueDateAbsolute = dueDate.Time
		}
		b.logger.Debug("created task from action item",
			"gong_call_id", call.GongCallID,
			"task", item.Description,
			"type", item.Type,
			"priority", item.Priority,
			"due_date_relative", item.DueDate,
			"due_date_absolute", dueDateAbsolute,
			"assignee", item.Assignee,
			"internal_email", assignee.String,
			"external_assignee", externalAssignee.String)
	}

	if tasksCreated > 0 {
		b.logger.Info("created tasks from action items",
			"gong_call_id", call.GongCallID,
			"tasksCreated", tasksCreated)
	}

	return tasksCreated
}

// matchAssigneeToParticipant attempts to match an assignee name to a call participant
// This is more reliable than matching against all users since we know who was on the call
// and we have their verified email addresses from the Gong call record.
func matchAssigneeToParticipant(assigneeName string, participants []db.ListInternalParticipantsByGongCallRow) string {
	if assigneeName == "" || len(participants) == 0 {
		return ""
	}

	assigneeLower := strings.ToLower(strings.TrimSpace(assigneeName))

	// Try exact name match first
	for _, p := range participants {
		if p.Name.Valid && p.Email.Valid && strings.ToLower(p.Name.String) == assigneeLower {
			return p.Email.String
		}
	}

	// Try first name only match
	for _, p := range participants {
		if p.Name.Valid && p.Email.Valid {
			nameParts := strings.Fields(p.Name.String)
			if len(nameParts) > 0 && strings.ToLower(nameParts[0]) == assigneeLower {
				return p.Email.String
			}
		}
	}

	// Try last name only match
	for _, p := range participants {
		if p.Name.Valid && p.Email.Valid {
			nameParts := strings.Fields(p.Name.String)
			if len(nameParts) > 1 && strings.ToLower(nameParts[len(nameParts)-1]) == assigneeLower {
				return p.Email.String
			}
		}
	}

	// Try contains match (for partial names or nicknames)
	for _, p := range participants {
		if p.Name.Valid && p.Email.Valid && strings.Contains(strings.ToLower(p.Name.String), assigneeLower) {
			return p.Email.String
		}
	}

	// Try reverse contains (assignee name contains participant name)
	// Useful when AI extracts "Kyle Leonard from Solo" and participant is "Kyle Leonard"
	for _, p := range participants {
		if p.Name.Valid && p.Email.Valid && strings.Contains(assigneeLower, strings.ToLower(p.Name.String)) {
			return p.Email.String
		}
	}

	return ""
}

// matchAssigneeToUser attempts to match an assignee name to a user in the database
// This is a fallback when participant matching doesn't work
func matchAssigneeToUser(assigneeName string, users []db.ListInternalUserNamesRow) string {
	if assigneeName == "" || len(users) == 0 {
		return ""
	}

	assigneeLower := strings.ToLower(assigneeName)

	// Try exact match first
	for _, user := range users {
		if user.Name.Valid && strings.ToLower(user.Name.String) == assigneeLower {
			return user.Email
		}
		// Also try full name from first + last
		if user.FirstName.Valid && user.LastName.Valid {
			fullName := strings.ToLower(user.FirstName.String + " " + user.LastName.String)
			if fullName == assigneeLower {
				return user.Email
			}
		}
	}

	// Try partial match (first name only)
	for _, user := range users {
		if user.FirstName.Valid && strings.ToLower(user.FirstName.String) == assigneeLower {
			return user.Email
		}
	}

	// Try contains match
	for _, user := range users {
		if user.Name.Valid && strings.Contains(strings.ToLower(user.Name.String), assigneeLower) {
			return user.Email
		}
	}

	return ""
}

// countParticipants counts participants from parties JSONB
func countParticipants(parties []byte) int {
	if len(parties) == 0 {
		return 0
	}

	var partyList []interface{}
	if err := json.Unmarshal(parties, &partyList); err != nil {
		return 0
	}
	return len(partyList)
}

// formatBriefAsFallback formats Gong's brief as a fallback summary
func formatBriefAsFallback(brief string) string {
	return `### 1. Executive Summary

- **Goal of the Meeting:** See Gong brief below
- **Overall Sentiment:** Unknown
- **Key Takeaway:** ` + brief + `

### 2. Team-Specific Insights

#### Sales (Commercial)
- N/A - Full AI analysis unavailable

#### Customer Success (Adoption & Health)
- N/A - Full AI analysis unavailable

#### Technical Support (Product & Issues)
- N/A - Full AI analysis unavailable

### 3. Technical Deep Dive

> Section skipped - Full AI analysis unavailable

### 4. Action Items

> No action items identified - Full AI analysis unavailable

### 5. Key Quotes

> No quotes extracted - Full AI analysis unavailable

---
*Note: This summary is based on Gong's automated brief. Full AI analysis was unavailable.*`
}

// linkCallsToCompanies retroactively links Gong calls to companies
// based on external participant email domains
func (b *SummaryBackfillEngine) linkCallsToCompanies(ctx context.Context) (int, error) {
	// Build domain lookup for company matching
	domainLookup, err := gong.NewDomainLookup(ctx, b.queries, b.logger)
	if err != nil {
		return 0, fmt.Errorf("building domain lookup: %w", err)
	}

	b.logger.Info("loaded company domains", "count", domainLookup.DomainCount(), "domains", domainLookup.GetDomains())

	// Fetch all Gong calls without company_id but with parties data
	calls, err := b.queries.ListGongCallsWithoutCompanyID(ctx)
	if err != nil {
		return 0, fmt.Errorf("fetching calls: %w", err)
	}

	if len(calls) == 0 {
		b.logger.Info("no calls without company_id found")
		return 0, nil
	}

	b.logger.Info("processing calls for company linking", "count", len(calls))

	linked := 0
	for _, call := range calls {
		// Parse parties JSON
		var parties []gong.Party
		if err := json.Unmarshal(call.Parties, &parties); err != nil {
			b.logger.Warn("failed to parse parties", "gong_call_id", call.GongCallID, "error", err)
			continue
		}

		// Log external participants for debugging
		var externalEmails []string
		for _, party := range parties {
			if party.AffiliationType == "External" && party.EmailAddress != "" {
				externalEmails = append(externalEmails, party.EmailAddress)
			}
		}

		if len(externalEmails) > 0 {
			b.logger.Info("call has external participants",
				"gong_call_id", call.GongCallID,
				"title", call.Title.String,
				"external_emails", externalEmails)
		}

		// Try to find company from external participants
		var companyID pgtype.UUID
		var matchedEmail string
		for _, party := range parties {
			if party.AffiliationType == "External" && party.EmailAddress != "" {
				if id := domainLookup.FindCompanyByEmail(party.EmailAddress); id != nil && id.Valid {
					companyID = *id
					matchedEmail = party.EmailAddress
					break
				}
			}
		}

		if !companyID.Valid {
			if len(externalEmails) > 0 {
				// Extract domains from emails for logging
				var domains []string
				for _, email := range externalEmails {
					parts := strings.Split(email, "@")
					if len(parts) == 2 {
						domains = append(domains, parts[1])
					}
				}
				b.logger.Info("no company match for external domains",
					"gong_call_id", call.GongCallID,
					"domains", domains)
			} else {
				b.logger.Info("call has no external participants with email",
					"gong_call_id", call.GongCallID,
					"title", call.Title.String)
			}
			continue
		}

		// Update the call with company_id
		err := b.queries.LinkGongCallToCompany(ctx, db.LinkGongCallToCompanyParams{
			ID:        call.ID,
			CompanyID: companyID,
		})
		if err != nil {
			b.logger.Warn("failed to link call to company", "gong_call_id", call.GongCallID, "error", err)
			continue
		}

		companyName := domainLookup.GetCompanyName(companyID)
		b.logger.Info("linked call to company",
			"gong_call_id", call.GongCallID,
			"title", call.Title.String,
			"company", companyName,
			"email", matchedEmail)
		linked++
	}

	b.logger.Info("company linking summary",
		"total", len(calls),
		"linked", linked,
		"unmatched", len(calls)-linked)

	return linked, nil
}
