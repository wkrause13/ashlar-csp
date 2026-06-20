package transcriptlogs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type transcriptLogEngineFakeQuerier struct {
	listFunc   func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error)
	updateFunc func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error)
	upsertFunc func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error)
	jobFunc    func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error)

	listArgs   []db.ListPendingActivityLogTranscriptsParams
	updateArgs []db.UpdateActivityLogTranscriptProcessingStatusParams
	upsertArgs []db.UpsertActivityLogTranscriptParams
	jobArgs    []db.ForceRequeueInteractionJobParams
	callOrder  []string
}

func (f *transcriptLogEngineFakeQuerier) ListPendingActivityLogTranscripts(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
	f.listArgs = append(f.listArgs, arg)
	f.callOrder = append(f.callOrder, "list")
	if f.listFunc == nil {
		return nil, nil
	}
	return f.listFunc(ctx, arg)
}

func (f *transcriptLogEngineFakeQuerier) UpdateActivityLogTranscriptProcessingStatus(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
	f.updateArgs = append(f.updateArgs, arg)
	f.callOrder = append(f.callOrder, "update:"+arg.ProcessingStatus)
	if f.updateFunc == nil {
		return db.ActivityLogTranscript{}, nil
	}
	return f.updateFunc(ctx, arg)
}

func (f *transcriptLogEngineFakeQuerier) UpsertActivityLogTranscript(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
	f.upsertArgs = append(f.upsertArgs, arg)
	f.callOrder = append(f.callOrder, "upsert")
	if f.upsertFunc == nil {
		return db.ActivityLogTranscript{}, nil
	}
	return f.upsertFunc(ctx, arg)
}

func (f *transcriptLogEngineFakeQuerier) ForceRequeueInteractionJob(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
	f.jobArgs = append(f.jobArgs, arg)
	f.callOrder = append(f.callOrder, "job")
	if f.jobFunc == nil {
		return db.InteractionJob{Status: "pending"}, nil
	}
	return f.jobFunc(ctx, arg)
}

type transcriptLogEngineFakeSummarizer struct {
	lastPrompt  string
	response    string
	err         error
	analyzeFunc func(ctx context.Context, prompt string) (string, error)
}

func (f *transcriptLogEngineFakeSummarizer) AnalyzeTranscriptLog(ctx context.Context, prompt string) (string, error) {
	f.lastPrompt = prompt
	if f.analyzeFunc != nil {
		return f.analyzeFunc(ctx, prompt)
	}
	if f.err != nil {
		return "", f.err
	}
	return f.response, nil
}

func TestTranscriptLogEngine_LoadsPendingTranscriptsAndPersistsArtifacts(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000101")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000102")

	rawTranscript := "Speaker 1: Hello there.\nAlice: We should follow up."
	expectedParsed := ParseTranscript(rawTranscript)

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{
			"shortSummary":"Short summary.",
			"detailedSummary":"Detailed summary.",
			"highlights":["First highlight","Second highlight"],
			"actionItems":[{"description":"Follow up","assignee":"Alice","priority":"medium","dueDate":"1 week"}],
			"callOutline":[{"section":"Intro","startTime":0,"duration":45}],
			"parsedTranscript":[{"speakerId":"Speaker 1","sentences":[{"text":"Hello there."}]},{"speakerId":"Alice","sentences":[{"text":"We should follow up."}]}]
		}`,
	}

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: rawTranscript, Valid: true},
					UpdatedAt:        pgtype.Timestamptz{Time: time.Unix(100, 0), Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(123, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				ParsedTranscript: arg.ParsedTranscript,
				ShortSummary:     arg.ShortSummary,
				DetailedSummary:  arg.DetailedSummary,
				CallOutline:      arg.CallOutline,
				Highlights:       arg.Highlights,
				ActionItems:      arg.ActionItems,
			}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{SourceType: arg.SourceType, SourceRecordID: arg.SourceRecordID, CompanyID: arg.CompanyID, Status: "pending"}, nil
		},
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
	if len(querier.listArgs) != 1 {
		t.Fatalf("ListPendingActivityLogTranscripts calls = %d, want 1", len(querier.listArgs))
	}
	if got := querier.listArgs[0].LimitVal; got != 50 {
		t.Fatalf("ListPendingActivityLogTranscripts limit = %d, want 50", got)
	}
	if got := querier.listArgs[0].OffsetVal; got != 0 {
		t.Fatalf("ListPendingActivityLogTranscripts offset = %d, want 0", got)
	}
	if !querier.listArgs[0].StaleBefore.Valid {
		t.Fatal("ListPendingActivityLogTranscripts stale_before should be populated")
	}
	if len(querier.updateArgs) != 2 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 2", len(querier.updateArgs))
	}
	if got := querier.updateArgs[0].ProcessingStatus; got != "processing" {
		t.Fatalf("processing update status = %q, want processing", got)
	}
	if got := querier.updateArgs[1].ProcessingStatus; got != "completed" {
		t.Fatalf("completion update status = %q, want completed", got)
	}
	if len(querier.upsertArgs) != 1 {
		t.Fatalf("UpsertActivityLogTranscript calls = %d, want 1", len(querier.upsertArgs))
	}
	if got := querier.upsertArgs[0].ProcessingStatus; got != "processing" {
		t.Fatalf("upsert processing status = %q, want processing", got)
	}
	if got := string(querier.upsertArgs[0].ParsedTranscript); got != mustJSON(t, expectedParsed) {
		t.Fatalf("parsed_transcript = %s, want %s", got, mustJSON(t, expectedParsed))
	}
	if !querier.upsertArgs[0].ProcessingStartedAt.Valid {
		t.Fatal("ProcessingStartedAt should be preserved when persisting artifacts")
	}
	if got := string(querier.upsertArgs[0].CallOutline); got != `[{"section":"Intro","startTime":0,"duration":45}]` {
		t.Fatalf("call_outline = %s", got)
	}
	if len(querier.jobArgs) != 1 {
		t.Fatalf("ForceRequeueInteractionJob calls = %d, want 1", len(querier.jobArgs))
	}
	if querier.jobArgs[0].SourceType != "activity_log" {
		t.Fatalf("ForceRequeueInteractionJob source type = %q, want activity_log", querier.jobArgs[0].SourceType)
	}
	if !strings.Contains(summarizer.lastPrompt, "Speaker 1: Hello there.") {
		t.Fatalf("prompt did not preserve speaker label: %s", summarizer.lastPrompt)
	}
	if strings.Contains(summarizer.lastPrompt, "Speaker Speaker 1:") {
		t.Fatalf("prompt double-prefixed speaker label: %s", summarizer.lastPrompt)
	}
}

func TestTranscriptLogEngine_ListsStaleProcessingRows(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000111")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000112")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			if !arg.StaleBefore.Valid {
				t.Fatal("ListPendingActivityLogTranscripts stale_before should be populated")
			}
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:       activityLogID,
					CompanyID:           companyID,
					ProcessingStatus:    "processing",
					ProcessingStartedAt: pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true},
					Content:             pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(123, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{SourceType: arg.SourceType, SourceRecordID: arg.SourceRecordID, CompanyID: arg.CompanyID, Status: "pending"}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
}

func TestTranscriptLogEngine_RequeueFailureMarksTranscriptFailed(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000151")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000152")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(456, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{}, errors.New("job insert failed")
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.upsertArgs) != 1 {
		t.Fatalf("UpsertActivityLogTranscript calls = %d, want 1", len(querier.upsertArgs))
	}
	if len(querier.updateArgs) != 3 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 3", len(querier.updateArgs))
	}
	if got := querier.updateArgs[2].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
	if got := querier.updateArgs[2].LastError.String; !strings.Contains(got, "job insert failed") {
		t.Fatalf("last_error = %q, want requeue failure", got)
	}
}

func TestTranscriptLogEngine_ProcessingStatusFailureMarksTranscriptFailed(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000156")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000157")

	updateCalls := 0
	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			updateCalls++
			if updateCalls == 1 && arg.ProcessingStatus == "processing" {
				return db.ActivityLogTranscript{}, context.Canceled
			}
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				LastError:        arg.LastError,
			}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.updateArgs) != 2 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 2", len(querier.updateArgs))
	}
	if got := querier.updateArgs[1].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
	if got := querier.updateArgs[1].LastError.String; !strings.Contains(got, "marking transcript processing") {
		t.Fatalf("last_error = %q, want processing-status failure", got)
	}
}

func TestTranscriptLogEngine_FailureMarkingIgnoresCanceledContext(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000166")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000167")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			if arg.ProcessingStatus == "failed" && ctx.Err() != nil {
				return db.ActivityLogTranscript{}, ctx.Err()
			}
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(456, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	summarizer := &transcriptLogEngineFakeSummarizer{
		analyzeFunc: func(ctx context.Context, prompt string) (string, error) {
			cancel()
			return "", context.Canceled
		},
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(ctx, 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.updateArgs) != 2 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 2", len(querier.updateArgs))
	}
	if got := querier.updateArgs[1].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
}

func TestTranscriptLogEngine_RequeueMustReturnPendingJob(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000171")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000172")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(456, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{Status: "completed"}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.updateArgs) != 3 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 3", len(querier.updateArgs))
	}
	if got := querier.updateArgs[2].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
	if got := querier.updateArgs[2].LastError.String; !strings.Contains(got, `status="completed"`) {
		t.Fatalf("last_error = %q, want non-pending requeue failure", got)
	}
}

func TestTranscriptLogEngine_MarksCompletedBeforeQueueingReindexJob(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000176")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000177")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(456, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{Status: "pending"}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
	gotOrder := strings.Join(querier.callOrder, ",")
	wantOrder := "list,update:processing,upsert,update:completed,job"
	if gotOrder != wantOrder {
		t.Fatalf("call order = %q, want %q", gotOrder, wantOrder)
	}
}

func TestTranscriptLogEngine_RenewsProcessingLeaseWhileWorkIsInFlight(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000181")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000182")

	var processingUpdates int32

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			if arg.ProcessingStatus == "processing" {
				atomic.AddInt32(&processingUpdates, 1)
			}
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{Status: "pending"}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		analyzeFunc: func(ctx context.Context, prompt string) (string, error) {
			time.Sleep(25 * time.Millisecond)
			return `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`, nil
		},
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	engine.leaseRefreshInterval = 5 * time.Millisecond

	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
	if got := atomic.LoadInt32(&processingUpdates); got < 2 {
		t.Fatalf("processing updates = %d, want at least 2 to prove lease renewal", got)
	}
}

func TestTranscriptLogEngine_ArtifactSaveFailureMarksTranscriptFailed(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000161")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000162")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(456, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{}, errors.New("artifact save failed")
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{"shortSummary":"Short","detailedSummary":"Detailed","highlights":[],"actionItems":[],"callOutline":[],"parsedTranscript":[]}`,
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.updateArgs) != 2 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 2", len(querier.updateArgs))
	}
	if got := querier.updateArgs[1].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
	if got := querier.updateArgs[1].LastError.String; !strings.Contains(got, "artifact save failed") {
		t.Fatalf("last_error = %q, want artifact save failure", got)
	}
	if len(querier.jobArgs) != 0 {
		t.Fatalf("ForceRequeueInteractionJob calls = %d, want 0", len(querier.jobArgs))
	}
}

func TestTranscriptLogEngine_FailureMarksTranscriptFailed(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000201")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000202")

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: "Alice: hello", Valid: true},
					UpdatedAt:        pgtype.Timestamptz{Time: time.Unix(200, 0), Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{ActivityLogID: arg.ActivityLogID, ProcessingStatus: arg.ProcessingStatus, LastError: arg.LastError}, nil
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{err: errors.New("gemini failed")}
	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())

	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("result = %+v, want one failure", result)
	}
	if len(querier.updateArgs) != 2 {
		t.Fatalf("UpdateActivityLogTranscriptProcessingStatus calls = %d, want 2", len(querier.updateArgs))
	}
	if got := querier.updateArgs[1].ProcessingStatus; got != "failed" {
		t.Fatalf("final status = %q, want failed", got)
	}
	if got := querier.updateArgs[1].LastError.String; !strings.Contains(got, "gemini failed") {
		t.Fatalf("last_error = %q, want gemini failure", got)
	}
	if len(querier.upsertArgs) != 0 {
		t.Fatalf("UpsertActivityLogTranscript calls = %d, want 0", len(querier.upsertArgs))
	}
	if len(querier.jobArgs) != 0 {
		t.Fatalf("CreateInteractionJob calls = %d, want 0", len(querier.jobArgs))
	}
}

func TestTranscriptLogEngine_PreservesParsedTranscriptTimingAndPromptTiming(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000211")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000212")

	rawTranscript := "[00:05 - 00:09] Alice: Hello there.\n[00:10] Bob: We should follow up."
	expectedParsed := ParseTranscript(rawTranscript)

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{
			"shortSummary":"Short summary.",
			"detailedSummary":"Detailed summary.",
			"highlights":["First highlight"],
			"actionItems":[],
			"callOutline":[],
			"parsedTranscript":[{"speakerId":"Alice","sentences":[{"text":"Hello there."}]},{"speakerId":"Bob","sentences":[{"text":"We should follow up."}]}]
		}`,
	}

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: rawTranscript, Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(789, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				ParsedTranscript: arg.ParsedTranscript,
			}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{SourceType: arg.SourceType, SourceRecordID: arg.SourceRecordID, CompanyID: arg.CompanyID, Status: "pending"}, nil
		},
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
	if len(querier.upsertArgs) != 1 {
		t.Fatalf("UpsertActivityLogTranscript calls = %d, want 1", len(querier.upsertArgs))
	}
	if got := string(querier.upsertArgs[0].ParsedTranscript); got != mustJSON(t, expectedParsed) {
		t.Fatalf("parsed_transcript = %s, want %s", got, mustJSON(t, expectedParsed))
	}
	if !strings.Contains(summarizer.lastPrompt, "[00:05 - 00:09] Alice: Hello there.") {
		t.Fatalf("prompt missing ranged timestamp: %s", summarizer.lastPrompt)
	}
	if !strings.Contains(summarizer.lastPrompt, "[00:10] Bob: We should follow up.") {
		t.Fatalf("prompt missing point timestamp: %s", summarizer.lastPrompt)
	}
}

func TestTranscriptLogEngine_PersistsModelNormalizedTranscriptAndPreservesLocalTiming(t *testing.T) {
	activityLogID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000221")
	companyID := mustTranscriptUUID(t, "00000000-0000-0000-0000-000000000222")

	rawTranscript := "[00:05] S1: Hello there."
	expectedParsed := []TranscriptSegment{
		{
			SpeakerID: "Alice",
			Topic:     "Introductions",
			Sentences: []TranscriptSentence{{
				Start: float64Ptr(5),
				Text:  "Hello there.",
			}},
		},
	}

	summarizer := &transcriptLogEngineFakeSummarizer{
		response: `{
			"shortSummary":"Short summary.",
			"detailedSummary":"Detailed summary.",
			"highlights":["First highlight"],
			"actionItems":[],
			"callOutline":[],
			"parsedTranscript":[{"speakerId":"Alice","topic":"Introductions","sentences":[{"text":"Hello there."}]}]
		}`,
	}

	querier := &transcriptLogEngineFakeQuerier{
		listFunc: func(ctx context.Context, arg db.ListPendingActivityLogTranscriptsParams) ([]db.ListPendingActivityLogTranscriptsRow, error) {
			return []db.ListPendingActivityLogTranscriptsRow{
				{
					ActivityLogID:    activityLogID,
					CompanyID:        companyID,
					ProcessingStatus: "pending",
					Content:          pgtype.Text{String: rawTranscript, Valid: true},
				},
			}, nil
		},
		updateFunc: func(ctx context.Context, arg db.UpdateActivityLogTranscriptProcessingStatusParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:       arg.ActivityLogID,
				ProcessingStatus:    arg.ProcessingStatus,
				ProcessingStartedAt: pgtype.Timestamptz{Time: time.Unix(789, 0), Valid: true},
				LastError:           arg.LastError,
			}, nil
		},
		upsertFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				ParsedTranscript: arg.ParsedTranscript,
			}, nil
		},
		jobFunc: func(ctx context.Context, arg db.ForceRequeueInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{SourceType: arg.SourceType, SourceRecordID: arg.SourceRecordID, CompanyID: arg.CompanyID, Status: "pending"}, nil
		},
	}

	engine := NewTranscriptLogEngine(querier, summarizer, testLogger())
	result, err := engine.Run(context.Background(), 50)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Processed != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want one success", result)
	}
	if len(querier.upsertArgs) != 1 {
		t.Fatalf("UpsertActivityLogTranscript calls = %d, want 1", len(querier.upsertArgs))
	}
	if got := string(querier.upsertArgs[0].ParsedTranscript); got != mustJSON(t, expectedParsed) {
		t.Fatalf("parsed_transcript = %s, want %s", got, mustJSON(t, expectedParsed))
	}
}

func mustTranscriptUUID(t *testing.T, raw string) pgtype.UUID {
	t.Helper()
	u, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("uuid.Parse(%q): %v", raw, err)
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func float64Ptr(v float64) *float64 {
	return &v
}
