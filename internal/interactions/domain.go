package interactions

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// SourceType identifies the source system for an interaction
type SourceType string

const (
	SourceTypeActivityLog    SourceType = "activity_log"
	SourceTypeGmailEmail     SourceType = "gmail_email"
	SourceTypeZendeskComment SourceType = "zendesk_comment"
	SourceTypeGongCall       SourceType = "gong_call"
	SourceTypeCalendarEvent  SourceType = "calendar_event"
	SourceTypeSlackMessage   SourceType = "slack_message"
)

// AllSourceTypes returns all supported source types in processing order
// These are content types that have text for AI/sentiment analysis
func AllSourceTypes() []SourceType {
	return []SourceType{
		SourceTypeActivityLog,
		SourceTypeGmailEmail,
		SourceTypeZendeskComment,
		SourceTypeGongCall,
		SourceTypeCalendarEvent,
		SourceTypeSlackMessage,
	}
}

// ChunkKind identifies the type of chunk
type ChunkKind string

const (
	ChunkKindFull        ChunkKind = "full"
	ChunkKindParagraph   ChunkKind = "paragraph"
	ChunkKindSpeakerTurn ChunkKind = "speaker_turn"
	ChunkKindWindow      ChunkKind = "window"
	ChunkKindSummary     ChunkKind = "summary"
)

// Interaction represents a unified customer interaction ready for processing
type Interaction struct {
	ID              pgtype.UUID
	CompanyID       pgtype.UUID
	SourceType      SourceType
	SourceRecordID  pgtype.UUID
	ConversationKey string
	OccurredAt      time.Time
	Title           string
	Preview         string
	Metadata        map[string]interface{}
}

// Chunk represents a semantic chunk of an interaction content
type Chunk struct {
	InteractionID pgtype.UUID
	CompanyID     pgtype.UUID
	SourceType    SourceType
	OccurredAt    time.Time
	ChunkIndex    int
	ChunkKind     ChunkKind
	StartMs       *int
	EndMs         *int
	Speaker       string
	Title         string
	Content       string
	ContentHash   []byte
	Metadata      map[string]interface{}
}

// BackfillOptions configures the backfill job
type BackfillOptions struct {
	Since       *time.Time
	CompanyID   *pgtype.UUID
	SourceTypes []SourceType
	BatchSize   int
}

// DefaultBackfillOptions returns sensible defaults
func DefaultBackfillOptions() BackfillOptions {
	// Default to 12 months ago
	since := time.Now().AddDate(-1, 0, 0)
	return BackfillOptions{
		Since:       &since,
		SourceTypes: AllSourceTypes(),
		BatchSize:   100,
	}
}

// BackfillResult contains the results of a backfill operation
type BackfillResult struct {
	InteractionsProcessed int
	InteractionsCreated   int
	ChunksCreated         int
	JobsEnqueued          int
	SkippedEmptyContent   int
	Errors                int
	Duration              time.Duration
	SourceResults         map[SourceType]*SourceResult
}

// SourceResult contains results for a single source type
type SourceResult struct {
	SourceType          SourceType
	RecordsProcessed    int
	InteractionsCreated int
	ChunksCreated       int
	JobsEnqueued        int
	Errors              int
	SkippedEmptyContent int
}

// NewBackfillResult creates a new result tracker
func NewBackfillResult() *BackfillResult {
	return &BackfillResult{
		SourceResults: make(map[SourceType]*SourceResult),
	}
}

// AddSourceResult adds results from a source processor
func (r *BackfillResult) AddSourceResult(sr *SourceResult) {
	r.SourceResults[sr.SourceType] = sr
	r.InteractionsProcessed += sr.RecordsProcessed
	r.InteractionsCreated += sr.InteractionsCreated
	r.ChunksCreated += sr.ChunksCreated
	r.JobsEnqueued += sr.JobsEnqueued
	r.SkippedEmptyContent += sr.SkippedEmptyContent
	r.Errors += sr.Errors
}
