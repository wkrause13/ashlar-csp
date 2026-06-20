package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// InteractionJobProcessor processes pending interaction creation jobs
type InteractionJobProcessor struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	logger  *slog.Logger

	// Source-specific processors
	processors map[string]SourceProcessor
}

// SourceProcessor is the interface for processing a specific source type
type SourceProcessor interface {
	ProcessJob(ctx context.Context, job db.InteractionJob) error
}

// InteractionJobResult contains the result of processing interaction jobs
type InteractionJobResult struct {
	Processed int
	Succeeded int
	Failed    int
}

// NewInteractionJobProcessor creates a new interaction job processor
func NewInteractionJobProcessor(pool *pgxpool.Pool, logger *slog.Logger) *InteractionJobProcessor {
	queries := db.New(pool)
	p := &InteractionJobProcessor{
		pool:       pool,
		queries:    queries,
		logger:     logger,
		processors: make(map[string]SourceProcessor),
	}

	// Register source processors
	p.processors["gong_call"] = NewGongCallProcessor(queries, logger)
	p.processors["gmail_email"] = NewGmailEmailProcessor(queries, logger)
	p.processors["calendar_event"] = NewCalendarEventProcessor(queries, logger)
	p.processors["zendesk_comment"] = NewZendeskCommentProcessor(queries, logger)
	p.processors["activity_log"] = NewActivityLogProcessor(queries, logger)

	return p
}

// ProcessBatch processes a batch of pending interaction jobs
func (p *InteractionJobProcessor) ProcessBatch(ctx context.Context, batchSize int, sourceType string) (*InteractionJobResult, error) {
	result := &InteractionJobResult{}

	// Get pending jobs (Column1 is the source_type filter, empty string means all)
	jobs, err := p.queries.GetPendingInteractionJobs(ctx, db.GetPendingInteractionJobsParams{
		Column1: sourceType, // Empty string means all source types (SQL uses $1::text IS NULL OR)
		Limit:   int32(batchSize),
	})
	if err != nil {
		return result, fmt.Errorf("fetching pending jobs: %w", err)
	}

	if len(jobs) == 0 {
		p.logger.Debug("no pending interaction jobs")
		return result, nil
	}

	p.logger.Info("processing interaction jobs", "count", len(jobs))

	for _, job := range jobs {
		result.Processed++

		processor, ok := p.processors[job.SourceType]
		if !ok {
			p.logger.Warn("unknown source type", "source_type", job.SourceType)
			result.Failed++
			continue
		}

		if err := processor.ProcessJob(ctx, job); err != nil {
			p.logger.Warn("failed to process job",
				"source_type", job.SourceType,
				"source_record_id", job.SourceRecordID,
				"error", err)

			// Mark job as failed
			_ = p.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
				SourceType:     job.SourceType,
				SourceRecordID: job.SourceRecordID,
				LastError:      pgtype.Text{String: err.Error(), Valid: true},
			})
			result.Failed++
			continue
		}

		// Mark job as completed
		_ = p.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
			SourceType:     job.SourceType,
			SourceRecordID: job.SourceRecordID,
		})
		result.Succeeded++
	}

	return result, nil
}

// Watch continuously processes interaction jobs
func (p *InteractionJobProcessor) Watch(ctx context.Context, interval time.Duration, batchSize int, sourceType string) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			result, err := p.ProcessBatch(ctx, batchSize, sourceType)
			if err != nil {
				p.logger.Error("batch processing failed", "error", err)
				continue
			}

			if result.Processed > 0 {
				p.logger.Info("processed interaction jobs",
					"processed", result.Processed,
					"succeeded", result.Succeeded,
					"failed", result.Failed)
			}
		}
	}
}

// ============================================================================
// Source-specific processors
// ============================================================================

// GongCallProcessor processes Gong call interaction jobs
type GongCallProcessor struct {
	queries *db.Queries
	logger  *slog.Logger
}

func NewGongCallProcessor(queries *db.Queries, logger *slog.Logger) *GongCallProcessor {
	return &GongCallProcessor{queries: queries, logger: logger}
}

func (p *GongCallProcessor) ProcessJob(ctx context.Context, job db.InteractionJob) error {
	// Fetch the Gong call
	call, err := p.queries.GetGongCallByID(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching gong call: %w", err)
	}

	// Build content from transcript
	content := ""
	if call.AiSummary.Valid && call.AiSummary.String != "" {
		content = call.AiSummary.String
	} else if call.Brief.Valid && call.Brief.String != "" {
		content = call.Brief.String
	}

	if call.Transcript != nil {
		// Add transcript content
		content += "\n\n" + string(call.Transcript)
	}

	// Create interaction using shared logic
	return p.createInteraction(ctx, job.SourceRecordID, job.CompanyID, call.Title, content, call.StartedAt)
}

func (p *GongCallProcessor) createInteraction(ctx context.Context, sourceRecordID, companyID pgtype.UUID, title pgtype.Text, content string, occurredAt pgtype.Timestamptz) error {
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil // Skip short content
	}

	safeTitle := ""
	if title.Valid {
		safeTitle = title.String
	}
	safePreview := interactions.ExtractPreview(normalized)

	// Upsert interaction
	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       companyID,
		SourceType:      string(interactions.SourceTypeGongCall),
		SourceRecordID:  sourceRecordID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      occurredAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	// Create single chunk
	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     companyID,
		SourceType:    string(interactions.SourceTypeGongCall),
		OccurredAt:    occurredAt,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       normalized,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	// Create embed job
	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	return err
}

// GmailEmailProcessor processes Gmail email interaction jobs
type GmailEmailProcessor struct {
	queries *db.Queries
	logger  *slog.Logger
}

func NewGmailEmailProcessor(queries *db.Queries, logger *slog.Logger) *GmailEmailProcessor {
	return &GmailEmailProcessor{queries: queries, logger: logger}
}

func (p *GmailEmailProcessor) ProcessJob(ctx context.Context, job db.InteractionJob) error {
	email, err := p.queries.GetGmailEmailByID(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching gmail email: %w", err)
	}

	// Build content
	content := ""
	if email.Subject.Valid {
		content = email.Subject.String
	}
	if email.BodyClean.Valid && email.BodyClean.String != "" {
		content += "\n\n" + email.BodyClean.String
	} else if email.BodyText.Valid && email.BodyText.String != "" {
		content += "\n\n" + email.BodyText.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil
	}

	safeTitle := ""
	if email.Subject.Valid {
		safeTitle = email.Subject.String
	}
	safePreview := interactions.ExtractPreview(normalized)

	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       job.CompanyID,
		SourceType:      string(interactions.SourceTypeGmailEmail),
		SourceRecordID:  job.SourceRecordID,
		ConversationKey: pgtype.Text{String: email.ThreadID, Valid: email.ThreadID != ""},
		OccurredAt:      email.ReceivedAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     job.CompanyID,
		SourceType:    string(interactions.SourceTypeGmailEmail),
		OccurredAt:    email.ReceivedAt,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       normalized,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	return err
}

// CalendarEventProcessor processes Calendar event interaction jobs
type CalendarEventProcessor struct {
	queries *db.Queries
	logger  *slog.Logger
}

func NewCalendarEventProcessor(queries *db.Queries, logger *slog.Logger) *CalendarEventProcessor {
	return &CalendarEventProcessor{queries: queries, logger: logger}
}

func (p *CalendarEventProcessor) ProcessJob(ctx context.Context, job db.InteractionJob) error {
	event, err := p.queries.GetCalendarEventByID(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching calendar event: %w", err)
	}

	content := ""
	if event.Title.Valid {
		content = event.Title.String
	}
	if event.Description.Valid && event.Description.String != "" {
		content += "\n\n" + event.Description.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil
	}

	safeTitle := ""
	if event.Title.Valid {
		safeTitle = event.Title.String
	}
	safePreview := interactions.ExtractPreview(normalized)

	conversationKey := event.EventID
	if event.RecurringEventID.Valid && event.RecurringEventID.String != "" {
		conversationKey = event.RecurringEventID.String
	}

	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       job.CompanyID,
		SourceType:      string(interactions.SourceTypeCalendarEvent),
		SourceRecordID:  job.SourceRecordID,
		ConversationKey: pgtype.Text{String: conversationKey, Valid: true},
		OccurredAt:      event.StartTime,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     job.CompanyID,
		SourceType:    string(interactions.SourceTypeCalendarEvent),
		OccurredAt:    event.StartTime,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       normalized,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	return err
}

// ZendeskCommentProcessor processes Zendesk comment interaction jobs
type ZendeskCommentProcessor struct {
	queries *db.Queries
	logger  *slog.Logger
}

func NewZendeskCommentProcessor(queries *db.Queries, logger *slog.Logger) *ZendeskCommentProcessor {
	return &ZendeskCommentProcessor{queries: queries, logger: logger}
}

func (p *ZendeskCommentProcessor) ProcessJob(ctx context.Context, job db.InteractionJob) error {
	comment, err := p.queries.GetCommentByID(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching zendesk comment: %w", err)
	}

	content := ""
	if comment.Body.Valid {
		content = comment.Body.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil
	}

	// Get ticket info for title
	ticket, err := p.queries.GetTicketByID(ctx, comment.TicketID)
	if err != nil {
		return fmt.Errorf("fetching ticket for comment: %w", err)
	}

	safeTitle := ""
	if ticket.Subject.Valid {
		safeTitle = ticket.Subject.String
	}
	safePreview := interactions.ExtractPreview(normalized)

	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       job.CompanyID,
		SourceType:      string(interactions.SourceTypeZendeskComment),
		SourceRecordID:  job.SourceRecordID,
		ConversationKey: pgtype.Text{String: formatUUID(comment.TicketID), Valid: true},
		OccurredAt:      comment.ZendeskCreatedAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     job.CompanyID,
		SourceType:    string(interactions.SourceTypeZendeskComment),
		OccurredAt:    comment.ZendeskCreatedAt,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       normalized,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	return err
}

// ActivityLogProcessor processes Activity log interaction jobs
type ActivityLogProcessor struct {
	queries activityLogJobQuerier
	logger  *slog.Logger
}

type activityLogJobQuerier interface {
	GetActivityLog(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error)
	GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error)
	UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error)
	DeleteInteractionChunksByInteractionID(ctx context.Context, interactionID pgtype.UUID) error
	UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error)
	CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error)
}

func NewActivityLogProcessor(queries activityLogJobQuerier, logger *slog.Logger) *ActivityLogProcessor {
	return &ActivityLogProcessor{queries: queries, logger: logger}
}

func (p *ActivityLogProcessor) ProcessJob(ctx context.Context, job db.InteractionJob) error {
	log, err := p.queries.GetActivityLog(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching activity log: %w", err)
	}
	if isTranscriptJobLog(log.ActivityTypeSystemType, log.CustomFieldValues) {
		return p.processTranscriptJob(ctx, job, log)
	}

	content := ""
	if log.Subject.Valid {
		content = log.Subject.String
	}
	if log.Content.Valid && log.Content.String != "" {
		content += "\n\n" + log.Content.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil
	}

	safeTitle := ""
	if log.Subject.Valid {
		safeTitle = log.Subject.String
	}
	safePreview := interactions.ExtractPreview(normalized)

	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       job.CompanyID,
		SourceType:      string(interactions.SourceTypeActivityLog),
		SourceRecordID:  job.SourceRecordID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      log.ActivityDate,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     job.CompanyID,
		SourceType:    string(interactions.SourceTypeActivityLog),
		OccurredAt:    log.ActivityDate,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       normalized,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	return err
}

func (p *ActivityLogProcessor) processTranscriptJob(ctx context.Context, job db.InteractionJob, log db.GetActivityLogRow) error {
	transcript, err := p.queries.GetActivityLogTranscript(ctx, job.SourceRecordID)
	if err != nil {
		return fmt.Errorf("fetching activity log transcript: %w", err)
	}

	chunks, preview, err := interactions.BuildActivityLogTranscriptInteractionData(
		transcript.ParsedTranscript,
		transcript.ShortSummary.String,
		transcript.DetailedSummary.String,
		transcript.Highlights,
		transcript.ActionItems,
		transcript.CallOutline,
	)
	if err != nil {
		return fmt.Errorf("building transcript interaction data: %w", err)
	}
	if len(chunks) == 0 {
		return nil
	}

	safeTitle := ""
	if log.Subject.Valid {
		safeTitle = log.Subject.String
	}
	safePreview := strings.ToValidUTF8(preview, "")

	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       job.CompanyID,
		SourceType:      string(interactions.SourceTypeActivityLog),
		SourceRecordID:  job.SourceRecordID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      log.ActivityDate,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        []byte("{}"),
	})
	if err != nil {
		return err
	}

	if err := p.queries.DeleteInteractionChunksByInteractionID(ctx, savedInter.ID); err != nil {
		return err
	}

	for _, chunk := range chunks {
		var startMs, endMs pgtype.Int8
		if chunk.StartMs != nil {
			startMs = pgtype.Int8{Int64: int64(*chunk.StartMs), Valid: true}
		}
		if chunk.EndMs != nil {
			endMs = pgtype.Int8{Int64: int64(*chunk.EndMs), Valid: true}
		}

		savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     job.CompanyID,
			SourceType:    string(interactions.SourceTypeActivityLog),
			OccurredAt:    log.ActivityDate,
			ChunkIndex:    int32(chunk.ChunkIndex),
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       startMs,
			EndMs:         endMs,
			Speaker:       pgtype.Text{String: chunk.Speaker, Valid: chunk.Speaker != ""},
			Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:       chunk.Content,
			ContentHash:   chunk.ContentHash,
			Metadata:      []byte("{}"),
		})
		if err != nil {
			return err
		}

		if _, err := p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		}); err != nil {
			return err
		}
	}

	return nil
}

func isTranscriptJobLog(systemType pgtype.Text, customFieldValues []byte) bool {
	if systemType.Valid && systemType.String == "transcript" {
		return true
	}
	if len(customFieldValues) == 0 {
		return false
	}

	var fields map[string]any
	if err := json.Unmarshal(customFieldValues, &fields); err != nil {
		return false
	}

	value, _ := fields["system_type"].(string)
	return value == "transcript"
}

// formatUUID formats a pgtype.UUID to string
func formatUUID(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}
