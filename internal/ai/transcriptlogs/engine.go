package transcriptlogs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/ai/summarizers"
	"github.com/solo-io/customer360/internal/db"
)

const transcriptLogSourceType = "activity_log"

const (
	transcriptLogStaleAfter      = 15 * time.Minute
	transcriptLogLeaseRefresh    = 5 * time.Minute
	transcriptLogStatusWriteTime = 5 * time.Second
)

// TranscriptLogQuerier captures the sqlc methods used by the transcript worker.
type TranscriptLogQuerier interface {
	ListPendingActivityLogTranscripts(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error)
	UpdateActivityLogTranscriptProcessingStatus(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error)
	UpsertActivityLogTranscript(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error)
	ForceRequeueInteractionJob(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error)
}

// TranscriptLogResult tracks batch processing progress.
type TranscriptLogResult struct {
	Processed int
	Succeeded int
	Failed    int
}

// TranscriptLogEngine processes pending transcript artifact rows.
type TranscriptLogEngine struct {
	queries              TranscriptLogQuerier
	client               summarizers.TranscriptLogSummarizer
	logger               *slog.Logger
	staleAfter           time.Duration
	leaseRefreshInterval time.Duration
	statusWriteTimeout   time.Duration
}

// NewTranscriptLogEngine constructs a worker for transcript artifact generation.
func NewTranscriptLogEngine(queries TranscriptLogQuerier, client summarizers.TranscriptLogSummarizer, logger *slog.Logger) *TranscriptLogEngine {
	if logger == nil {
		logger = slog.Default()
	}

	return &TranscriptLogEngine{
		queries:              queries,
		client:               client,
		logger:               logger,
		staleAfter:           transcriptLogStaleAfter,
		leaseRefreshInterval: transcriptLogLeaseRefresh,
		statusWriteTimeout:   transcriptLogStatusWriteTime,
	}
}

// Run processes pending transcript logs in batches until none remain.
func (e *TranscriptLogEngine) Run(ctx context.Context, batchSize int) (*TranscriptLogResult, error) {
	if batchSize <= 0 {
		batchSize = 50
	}

	result := &TranscriptLogResult{}
	staleAfter := e.staleAfter
	if staleAfter <= 0 {
		staleAfter = transcriptLogStaleAfter
	}
	for {
		rows, err := e.queries.ListPendingActivityLogTranscripts(ctx, db.ListPendingActivityLogTranscriptsParams{
			StaleBefore: pgtype.Timestamptz{
				Time:  time.Now().Add(-staleAfter),
				Valid: true,
			},
			LimitVal:  int32(batchSize),
			OffsetVal: 0,
		})
		if err != nil {
			return result, fmt.Errorf("listing pending transcript logs: %w", err)
		}
		if len(rows) == 0 {
			return result, nil
		}

		for _, row := range rows {
			result.Processed++
			if err := e.processOne(ctx, row); err != nil {
				result.Failed++
				e.logger.Warn("failed to process transcript log",
					"activity_log_id", row.ActivityLogID,
					"error", err)
				continue
			}
			result.Succeeded++
		}

		if len(rows) < batchSize {
			return result, nil
		}
	}
}

func (e *TranscriptLogEngine) processOne(ctx context.Context, row db.ListPendingActivityLogTranscriptsRow) error {
	rawTranscript := strings.TrimSpace(row.Content.String)
	if !row.Content.Valid || rawTranscript == "" {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("activity log content is empty"))
	}

	statusRow, err := e.queries.UpdateActivityLogTranscriptProcessingStatus(ctx, db.UpdateActivityLogTranscriptProcessingStatusParams{
		ActivityLogID:    row.ActivityLogID,
		ProcessingStatus: "processing",
		LastError:        pgtype.Text{},
	})
	if err != nil {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("marking transcript processing: %w", err))
	}

	stopLeaseRefresh := e.startLeaseRefresh(ctx, row.ActivityLogID)
	leaseStopped := false
	stopLease := func() {
		if leaseStopped {
			return
		}
		stopLeaseRefresh()
		leaseStopped = true
	}
	fail := func(cause error) error {
		stopLease()
		return e.markFailed(ctx, row.ActivityLogID, cause)
	}
	defer stopLease()

	segments := ParseTranscript(rawTranscript)
	if len(segments) == 0 {
		return fail(fmt.Errorf("parsed transcript was empty"))
	}

	promptTranscript := buildTranscriptPromptText(segments)
	if strings.TrimSpace(promptTranscript) == "" {
		return fail(fmt.Errorf("prompt transcript was empty"))
	}

	result, err := e.client.AnalyzeTranscriptLog(ctx, promptTranscript)
	if err != nil {
		return fail(fmt.Errorf("summarizing transcript: %w", err))
	}

	resp, err := ParseResponse(result)
	if err != nil {
		return fail(fmt.Errorf("parsing transcript summary: %w", err))
	}

	highlights := resp.Highlights
	if highlights == nil {
		highlights = []string{}
	}
	actionItems := resp.ActionItems
	if actionItems == nil {
		actionItems = []ActionItem{}
	}
	callOutline := resp.CallOutline
	if callOutline == nil {
		callOutline = []CallOutlineItem{}
	}

	processingStartedAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	if statusRow.ProcessingStartedAt.Valid {
		processingStartedAt = statusRow.ProcessingStartedAt
	}

	stopLease()
	persistedSegments := mergeParsedTranscriptSegments(segments, resp.ParsedTranscript)

	persistCtx, cancelPersist := e.persistenceContext(ctx)
	defer cancelPersist()

	if _, err := e.queries.UpsertActivityLogTranscript(persistCtx, db.UpsertActivityLogTranscriptParams{
		ActivityLogID:       row.ActivityLogID,
		ProcessingStatus:    "processing",
		ParsedTranscript:    mustMarshalJSON(persistedSegments),
		ShortSummary:        textOrNull(resp.ShortSummary),
		DetailedSummary:     textOrNull(resp.DetailedSummary),
		CallOutline:         mustMarshalJSON(callOutline),
		Highlights:          mustMarshalJSON(highlights),
		ActionItems:         mustMarshalJSON(actionItems),
		LastError:           pgtype.Text{},
		ProcessingStartedAt: processingStartedAt,
		ProcessedAt:         pgtype.Timestamptz{},
	}); err != nil {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("saving transcript artifacts: %w", err))
	}

	if _, err := e.queries.UpdateActivityLogTranscriptProcessingStatus(persistCtx, db.UpdateActivityLogTranscriptProcessingStatusParams{
		ActivityLogID:    row.ActivityLogID,
		ProcessingStatus: "completed",
		LastError:        pgtype.Text{},
	}); err != nil {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("marking transcript completed: %w", err))
	}

	job, err := e.queries.ForceRequeueInteractionJob(persistCtx, db.ForceRequeueInteractionJobParams{
		SourceType:     transcriptLogSourceType,
		SourceRecordID: row.ActivityLogID,
		CompanyID:      row.CompanyID,
	})
	if err != nil {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("queueing activity log reindexing: %w", err))
	}
	if job.Status != "pending" {
		return e.markFailed(ctx, row.ActivityLogID, fmt.Errorf("activity log reindexing job status=%q, want pending", job.Status))
	}

	return nil
}

func (e *TranscriptLogEngine) markFailed(ctx context.Context, activityLogID pgtype.UUID, cause error) error {
	cleanupCtx, cancel := e.persistenceContext(ctx)
	defer cancel()

	if _, err := e.queries.UpdateActivityLogTranscriptProcessingStatus(cleanupCtx, db.UpdateActivityLogTranscriptProcessingStatusParams{
		ActivityLogID:    activityLogID,
		ProcessingStatus: "failed",
		LastError:        pgtype.Text{String: cause.Error(), Valid: true},
	}); err != nil {
		return fmt.Errorf("%w; marking failed: %v", cause, err)
	}
	return cause
}

func (e *TranscriptLogEngine) persistenceContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := e.statusWriteTimeout
	if timeout <= 0 {
		timeout = transcriptLogStatusWriteTime
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

func (e *TranscriptLogEngine) startLeaseRefresh(ctx context.Context, activityLogID pgtype.UUID) func() {
	interval := e.leaseRefreshInterval
	if interval <= 0 {
		return func() {}
	}

	ticker := time.NewTicker(interval)
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	baseCtx := context.WithoutCancel(ctx)

	go func() {
		defer close(doneCh)
		defer ticker.Stop()

		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				renewCtx, cancel := e.persistenceContext(baseCtx)
				_, err := e.queries.UpdateActivityLogTranscriptProcessingStatus(renewCtx, db.UpdateActivityLogTranscriptProcessingStatusParams{
					ActivityLogID:    activityLogID,
					ProcessingStatus: "processing",
					LastError:        pgtype.Text{},
				})
				cancel()
				if err != nil {
					e.logger.Warn("failed to refresh transcript processing lease",
						"activity_log_id", activityLogID,
						"error", err)
				}
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopCh)
			<-doneCh
		})
	}
}

func buildTranscriptPromptText(segments []TranscriptSegment) string {
	var b strings.Builder
	for _, segment := range segments {
		if strings.TrimSpace(segment.Topic) != "" {
			b.WriteString("[Topic: ")
			b.WriteString(strings.TrimSpace(segment.Topic))
			b.WriteString("]\n")
		}

		speaker := strings.TrimSpace(segment.SpeakerID)
		if speaker == "" {
			speaker = "Speaker"
		}

		for _, sentence := range segment.Sentences {
			text := strings.TrimSpace(sentence.Text)
			if text == "" {
				continue
			}
			if timing := formatPromptTiming(sentence.Start, sentence.End); timing != "" {
				b.WriteString(timing)
				b.WriteByte(' ')
			}
			b.WriteString(speaker)
			b.WriteString(": ")
			b.WriteString(text)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

func formatPromptTiming(start, end *float64) string {
	if start == nil && end == nil {
		return ""
	}
	if start != nil && end != nil {
		return "[" + formatPromptTimestamp(*start) + " - " + formatPromptTimestamp(*end) + "]"
	}
	if start != nil {
		return "[" + formatPromptTimestamp(*start) + "]"
	}
	return "[" + formatPromptTimestamp(*end) + "]"
}

func formatPromptTimestamp(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}

	totalMillis := int(math.Round(seconds * 1000))
	hours := totalMillis / (60 * 60 * 1000)
	totalMillis %= 60 * 60 * 1000
	minutes := totalMillis / (60 * 1000)
	totalMillis %= 60 * 1000
	wholeSeconds := totalMillis / 1000
	millis := totalMillis % 1000

	if hours > 0 {
		if millis > 0 {
			return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, minutes, wholeSeconds, millis)
		}
		return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, wholeSeconds)
	}
	if millis > 0 {
		return fmt.Sprintf("%02d:%02d.%03d", minutes, wholeSeconds, millis)
	}
	return fmt.Sprintf("%02d:%02d", minutes, wholeSeconds)
}

func mustMarshalJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("[]")
	}
	if string(b) == "null" {
		return []byte("[]")
	}
	return b
}

func mergeParsedTranscriptSegments(localSegments, normalizedSegments []TranscriptSegment) []TranscriptSegment {
	if len(normalizedSegments) == 0 {
		return cloneTranscriptSegments(localSegments)
	}

	localSentences := flattenTranscriptSentences(localSegments)
	localSentenceIndex := 0

	merged := make([]TranscriptSegment, 0, len(normalizedSegments))
	for segmentIndex, normalized := range normalizedSegments {
		mergedSegment := TranscriptSegment{
			SpeakerID: strings.TrimSpace(normalized.SpeakerID),
			Topic:     strings.TrimSpace(normalized.Topic),
			Sentences: make([]TranscriptSentence, 0, len(normalized.Sentences)),
		}

		if mergedSegment.SpeakerID == "" {
			if segmentIndex < len(localSegments) && strings.TrimSpace(localSegments[segmentIndex].SpeakerID) != "" {
				mergedSegment.SpeakerID = strings.TrimSpace(localSegments[segmentIndex].SpeakerID)
			} else {
				mergedSegment.SpeakerID = fallbackSpeakerLabel(segmentIndex + 1)
			}
		}
		if mergedSegment.Topic == "" && segmentIndex < len(localSegments) {
			mergedSegment.Topic = strings.TrimSpace(localSegments[segmentIndex].Topic)
		}

		if len(normalized.Sentences) == 0 && segmentIndex < len(localSegments) {
			mergedSegment.Sentences = cloneTranscriptSentences(localSegments[segmentIndex].Sentences)
			localSentenceIndex += len(localSegments[segmentIndex].Sentences)
			if len(mergedSegment.Sentences) > 0 {
				merged = append(merged, mergedSegment)
			}
			continue
		}

		for sentenceIndex, normalizedSentence := range normalized.Sentences {
			mergedSentence := TranscriptSentence{
				Start: cloneFloat64Pointer(normalizedSentence.Start),
				End:   cloneFloat64Pointer(normalizedSentence.End),
				Text:  strings.TrimSpace(normalizedSentence.Text),
			}

			if mergedSentence.Text == "" && segmentIndex < len(localSegments) && sentenceIndex < len(localSegments[segmentIndex].Sentences) {
				mergedSentence.Text = strings.TrimSpace(localSegments[segmentIndex].Sentences[sentenceIndex].Text)
			}

			if localSentenceIndex < len(localSentences) {
				localSentence := localSentences[localSentenceIndex]
				if mergedSentence.Start == nil {
					mergedSentence.Start = cloneFloat64Pointer(localSentence.Start)
				}
				if mergedSentence.End == nil {
					mergedSentence.End = cloneFloat64Pointer(localSentence.End)
				}
			}
			localSentenceIndex++

			if mergedSentence.Text == "" {
				continue
			}
			mergedSegment.Sentences = append(mergedSegment.Sentences, mergedSentence)
		}

		if len(mergedSegment.Sentences) == 0 {
			continue
		}
		merged = append(merged, mergedSegment)
	}

	if len(merged) == 0 {
		return cloneTranscriptSegments(localSegments)
	}
	return merged
}

func flattenTranscriptSentences(segments []TranscriptSegment) []TranscriptSentence {
	total := 0
	for _, segment := range segments {
		total += len(segment.Sentences)
	}

	sentences := make([]TranscriptSentence, 0, total)
	for _, segment := range segments {
		sentences = append(sentences, cloneTranscriptSentences(segment.Sentences)...)
	}
	return sentences
}

func cloneTranscriptSegments(segments []TranscriptSegment) []TranscriptSegment {
	cloned := make([]TranscriptSegment, 0, len(segments))
	for _, segment := range segments {
		cloned = append(cloned, TranscriptSegment{
			SpeakerID: strings.TrimSpace(segment.SpeakerID),
			Topic:     strings.TrimSpace(segment.Topic),
			Sentences: cloneTranscriptSentences(segment.Sentences),
		})
	}
	return cloned
}

func cloneTranscriptSentences(sentences []TranscriptSentence) []TranscriptSentence {
	cloned := make([]TranscriptSentence, 0, len(sentences))
	for _, sentence := range sentences {
		cloned = append(cloned, TranscriptSentence{
			Start: cloneFloat64Pointer(sentence.Start),
			End:   cloneFloat64Pointer(sentence.End),
			Text:  strings.TrimSpace(sentence.Text),
		})
	}
	return cloned
}

func cloneFloat64Pointer(v *float64) *float64 {
	if v == nil {
		return nil
	}
	cloned := *v
	return &cloned
}

func textOrNull(v string) pgtype.Text {
	v = strings.TrimSpace(v)
	if v == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: v, Valid: true}
}
