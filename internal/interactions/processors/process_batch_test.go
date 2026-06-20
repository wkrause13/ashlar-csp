package processors

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func testUUID(b byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{b}, Valid: true}
}

func testTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func TestActivityLogProcessor_ProcessBatch_SavepointsAndCounters(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	companyID := testUUID(1)
	since := now.Add(-24 * time.Hour)

	store := &fakeStore{
		activityLogs: []db.ListActivityLogsForBackfillRow{
			{
				ID:               testUUID(10),
				CompanyID:        companyID,
				ActivityTypeID:   testUUID(11),
				ActivityTypeName: pgtype.Text{String: "Call", Valid: true},
				Subject:          pgtype.Text{String: "Subject A", Valid: true},
				Content:          pgtype.Text{String: "0123456789", Valid: true},
				ActivityDate:     testTimestamptz(now),
				CreatedByUserID:  testUUID(12),
			},
			{
				ID:               testUUID(20),
				CompanyID:        companyID,
				ActivityTypeID:   testUUID(21),
				ActivityTypeName: pgtype.Text{String: "Email", Valid: true},
				Subject:          pgtype.Text{String: "Subject B", Valid: true},
				Content:          pgtype.Text{String: "abcdefghij", Valid: true},
				ActivityDate:     testTimestamptz(now.Add(-time.Hour)),
				CreatedByUserID:  testUUID(22),
			},
		},
	}

	p := &ActivityLogProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 2, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if len(store.listActivityLogsArgs) != 1 {
		t.Fatalf("ListActivityLogsForBackfill calls = %d, want 1", len(store.listActivityLogsArgs))
	}
	if got := store.listActivityLogsArgs[0].Limit; got != 2 {
		t.Fatalf("ListActivityLogsForBackfill limit = %d, want 2", got)
	}
	if got := store.listActivityLogsArgs[0].Offset; got != 0 {
		t.Fatalf("ListActivityLogsForBackfill offset = %d, want 0", got)
	}

	if store.withinTxCalls != 1 {
		t.Fatalf("WithinTx calls = %d, want 1", store.withinTxCalls)
	}
	if store.lastTx == nil {
		t.Fatal("WithinTx did not capture tx")
	}

	wantExec := []string{
		"SAVEPOINT sp_0",
		"RELEASE SAVEPOINT sp_0",
		"SAVEPOINT sp_1",
		"RELEASE SAVEPOINT sp_1",
	}
	if got := store.lastTx.execCalls; len(got) != len(wantExec) {
		t.Fatalf("Exec calls = %v, want %v", got, wantExec)
	} else {
		for i := range wantExec {
			if got[i] != wantExec[i] {
				t.Fatalf("Exec[%d] = %q, want %q", i, got[i], wantExec[i])
			}
		}
	}

	if result.RecordsProcessed != 2 {
		t.Fatalf("RecordsProcessed = %d, want 2", result.RecordsProcessed)
	}
	if result.Errors != 0 {
		t.Fatalf("Errors = %d, want 0", result.Errors)
	}
	if result.InteractionsCreated != 2 || result.ChunksCreated != 2 || result.JobsEnqueued != 2 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 2/2/2", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
}

type transcriptActivityLogStore struct {
	*fakeStore
	transcript      db.ActivityLogTranscript
	transcriptCalls int
}

func (s *transcriptActivityLogStore) GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error) {
	s.transcriptCalls++
	return s.transcript, nil
}

func TestTranscriptActivityLogBackfillProcessor_UsesTranscriptChunks(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	companyID := testUUID(51)
	since := now.Add(-24 * time.Hour)

	store := &transcriptActivityLogStore{
		fakeStore: &fakeStore{
			activityLogs: []db.ListActivityLogsForBackfillRow{
				{
					ID:                testUUID(52),
					CompanyID:         companyID,
					ActivityTypeID:    testUUID(53),
					ActivityTypeName:  pgtype.Text{String: "Transcript", Valid: true},
					Subject:           pgtype.Text{String: "Transcript subject", Valid: true},
					Content:           pgtype.Text{String: "Alice: hello", Valid: true},
					ActivityDate:      testTimestamptz(now),
					CreatedByUserID:   testUUID(54),
					CustomFieldValues: []byte(`{"system_type":"transcript"}`),
				},
			},
		},
		transcript: db.ActivityLogTranscript{
			ParsedTranscript: []byte(`[{"speakerId":"Alice","sentences":[{"start":0,"end":15,"text":"Backfill transcript chunk."}]}]`),
			ShortSummary:     pgtype.Text{String: "Backfill summary.", Valid: true},
		},
	}

	p := &ActivityLogProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if store.transcriptCalls != 1 {
		t.Fatalf("GetActivityLogTranscript calls = %d, want 1", store.transcriptCalls)
	}
	if result.InteractionsCreated != 1 || result.ChunksCreated != 2 || result.JobsEnqueued != 2 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 1/2/2", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
	if store.lastTx == nil {
		t.Fatal("expected tx to be captured")
	}
	if len(store.lastTx.upsertInteractionArgs) != 1 {
		t.Fatalf("UpsertInteraction calls = %d, want 1", len(store.lastTx.upsertInteractionArgs))
	}
	if got := store.lastTx.upsertInteractionArgs[0].Preview.String; got != "Backfill summary." {
		t.Fatalf("preview = %q, want summary preview", got)
	}
	if len(store.lastTx.upsertChunkArgs) != 2 {
		t.Fatalf("UpsertInteractionChunk calls = %d, want 2", len(store.lastTx.upsertChunkArgs))
	}
	if got := store.lastTx.upsertChunkArgs[0].ChunkKind; got != string(interactions.ChunkKindSummary) {
		t.Fatalf("chunk[0].kind = %q, want %q", got, interactions.ChunkKindSummary)
	}
	if got := store.lastTx.upsertChunkArgs[1].ChunkKind; got != string(interactions.ChunkKindSpeakerTurn) {
		t.Fatalf("chunk[1].kind = %q, want %q", got, interactions.ChunkKindSpeakerTurn)
	}
}

func TestCalendarEventProcessor_ProcessBatch_SavepointsAndCounters(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)
	companyID := testUUID(2)
	since := now.Add(-24 * time.Hour)

	attendees, err := json.Marshal([]CalendarAttendee{{Email: "a@example.com"}})
	if err != nil {
		t.Fatalf("marshal attendees: %v", err)
	}

	store := &fakeStore{
		calendarEvents: []db.ListCalendarEventsForBackfillRow{
			{
				ID:             testUUID(30),
				CompanyID:      companyID,
				EventID:        "evt_1",
				CalendarID:     "cal_1",
				Title:          pgtype.Text{String: "Weekly sync", Valid: true},
				Description:    pgtype.Text{String: "0123456789", Valid: true},
				Location:       pgtype.Text{String: "HQ", Valid: true},
				StartTime:      testTimestamptz(now),
				OrganizerEmail: pgtype.Text{String: "org@example.com", Valid: true},
				Attendees:      attendees,
				Status:         "confirmed",
			},
		},
	}

	p := &CalendarEventProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if store.withinTxCalls != 1 || store.lastTx == nil {
		t.Fatalf("WithinTx calls = %d (tx nil=%v), want 1 and non-nil", store.withinTxCalls, store.lastTx == nil)
	}
	wantExec := []string{"SAVEPOINT sp_0", "RELEASE SAVEPOINT sp_0"}
	if got := store.lastTx.execCalls; len(got) != len(wantExec) {
		t.Fatalf("Exec calls = %v, want %v", got, wantExec)
	}

	if result.RecordsProcessed != 1 || result.Errors != 0 {
		t.Fatalf("RecordsProcessed/Errors = %d/%d, want 1/0", result.RecordsProcessed, result.Errors)
	}
	if result.InteractionsCreated != 1 || result.ChunksCreated != 1 || result.JobsEnqueued != 1 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 1/1/1", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
}

func TestGmailEmailProcessor_ProcessBatch_SavepointsAndCounters(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	companyID := testUUID(3)
	since := now.Add(-24 * time.Hour)

	store := &fakeStore{
		gmailEmails: []db.ListGmailEmailsForBackfillRow{
			{
				ID:          testUUID(40),
				CompanyID:   companyID,
				ThreadID:    "thread_1",
				FromAddress: "customer@example.com",
				ToAddresses: []string{"info@solo.io"},
				Subject:     pgtype.Text{String: "Hello", Valid: true},
				BodyText:    pgtype.Text{String: "0123456789", Valid: true},
				ReceivedAt:  testTimestamptz(now),
			},
			{
				ID:          testUUID(41),
				CompanyID:   companyID,
				ThreadID:    "thread_2",
				FromAddress: "customer@example.com",
				ToAddresses: []string{"info@solo.io"},
				Subject:     pgtype.Text{String: "Empty", Valid: true},
				BodyText:    pgtype.Text{String: "", Valid: true},
				Snippet:     pgtype.Text{String: "", Valid: true},
				ReceivedAt:  testTimestamptz(now),
			},
		},
	}

	p := &GmailEmailProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 2, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if store.withinTxCalls != 1 || store.lastTx == nil {
		t.Fatalf("WithinTx calls = %d (tx nil=%v), want 1 and non-nil", store.withinTxCalls, store.lastTx == nil)
	}
	wantExec := []string{
		"SAVEPOINT sp_0",
		"RELEASE SAVEPOINT sp_0",
		"SAVEPOINT sp_1",
		"RELEASE SAVEPOINT sp_1",
	}
	if got := store.lastTx.execCalls; len(got) != len(wantExec) {
		t.Fatalf("Exec calls = %v, want %v", got, wantExec)
	}

	if result.RecordsProcessed != 2 || result.Errors != 0 {
		t.Fatalf("RecordsProcessed/Errors = %d/%d, want 2/0", result.RecordsProcessed, result.Errors)
	}
	if result.InteractionsCreated != 1 || result.ChunksCreated != 1 || result.JobsEnqueued != 1 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 1/1/1", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
	if result.SkippedEmptyContent != 1 {
		t.Fatalf("SkippedEmptyContent = %d, want 1", result.SkippedEmptyContent)
	}
}

func TestGmailEmailProcessor_ProcessBatch_BodyClean(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	companyID := testUUID(3)
	since := now.Add(-24 * time.Hour)

	store := &fakeStore{
		gmailEmails: []db.ListGmailEmailsForBackfillRow{
			{
				ID:          testUUID(42),
				CompanyID:   companyID,
				ThreadID:    "thread_3",
				FromAddress: "customer@example.com",
				ToAddresses: []string{"info@solo.io"},
				Subject:     pgtype.Text{String: "Hello", Valid: true},
				BodyText:    pgtype.Text{String: "Full text\n\nOn ... wrote:\n> Quote", Valid: true},
				BodyClean:   pgtype.Text{String: "Cleaned text", Valid: true},
				ReceivedAt:  testTimestamptz(now),
			},
		},
	}

	p := &GmailEmailProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if result.InteractionsCreated != 1 {
		t.Fatalf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
	}

	// Verify that the interaction content uses BodyClean
	// We check the first chunk of the created interaction
	if len(store.lastTx.upsertChunkArgs) == 0 {
		t.Fatal("No chunks created")
	}

	content := store.lastTx.upsertChunkArgs[0].Content
	if got, want := content, "Hello\n\nCleaned text"; got != want {
		t.Errorf("Chunk content = %q, want %q", got, want)
	}
}

func TestGongCallProcessor_ProcessBatch_SavepointsAndCounters(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 4, 5, 6, 7, 8, 0, time.UTC)
	companyID := testUUID(4)
	since := now.Add(-24 * time.Hour)

	transcript := []byte(`[{"speakerId":"spk1","topic":"","sentences":[{"start":0.0,"end":1.0,"text":"hello world!!!"}]}]`)

	store := &fakeStore{
		gongCalls: []db.ListGongCallsForBackfillRow{
			{
				ID:         testUUID(50),
				CompanyID:  companyID,
				GongCallID: "gong_1",
				Title:      pgtype.Text{String: "Discovery call", Valid: true},
				StartedAt:  testTimestamptz(now),
				Transcript: transcript,
			},
		},
	}

	p := &GongCallProcessor{
		BaseProcessor: NewBaseProcessor(store, testLogger()),
	}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if store.withinTxCalls != 1 || store.lastTx == nil {
		t.Fatalf("WithinTx calls = %d (tx nil=%v), want 1 and non-nil", store.withinTxCalls, store.lastTx == nil)
	}
	wantExec := []string{"SAVEPOINT sp_0", "RELEASE SAVEPOINT sp_0"}
	if got := store.lastTx.execCalls; len(got) != len(wantExec) {
		t.Fatalf("Exec calls = %v, want %v", got, wantExec)
	}

	if result.RecordsProcessed != 1 || result.Errors != 0 {
		t.Fatalf("RecordsProcessed/Errors = %d/%d, want 1/0", result.RecordsProcessed, result.Errors)
	}
	if result.InteractionsCreated != 1 || result.ChunksCreated != 1 || result.JobsEnqueued != 1 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 1/1/1", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
}

func TestGongCallProcessor_ProcessBatch_InvalidTranscriptIsSkipped(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 4, 5, 6, 7, 8, 0, time.UTC)
	companyID := testUUID(4)
	since := now.Add(-24 * time.Hour)

	store := &fakeStore{
		gongCalls: []db.ListGongCallsForBackfillRow{
			{
				ID:         testUUID(51),
				CompanyID:  companyID,
				GongCallID: "gong_invalid",
				Title:      pgtype.Text{String: "Broken transcript", Valid: true},
				StartedAt:  testTimestamptz(now),
				Transcript: []byte(`{"not":"an array"`),
			},
		},
	}

	p := &GongCallProcessor{
		BaseProcessor: NewBaseProcessor(store, testLogger()),
	}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if result.RecordsProcessed != 1 || result.Errors != 0 {
		t.Fatalf("RecordsProcessed/Errors = %d/%d, want 1/0", result.RecordsProcessed, result.Errors)
	}
	if result.SkippedEmptyContent != 1 {
		t.Fatalf("SkippedEmptyContent = %d, want 1", result.SkippedEmptyContent)
	}
	if result.InteractionsCreated != 0 || result.ChunksCreated != 0 || result.JobsEnqueued != 0 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 0/0/0", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
}

func TestZendeskCommentProcessor_ProcessBatch_SavepointsAndCounters(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	companyID := testUUID(5)
	since := now.Add(-24 * time.Hour)

	store := &fakeStore{
		zendeskComments: []db.ListZendeskCommentsForBackfillRow{
			{
				ID:               testUUID(60),
				CompanyID:        companyID,
				TicketID:         testUUID(61),
				TicketSubject:    pgtype.Text{String: "Bug report", Valid: true},
				Body:             pgtype.Text{String: "0123456789", Valid: true},
				ZendeskCreatedAt: testTimestamptz(now),
			},
		},
	}

	p := &ZendeskCommentProcessor{BaseProcessor: NewBaseProcessor(store, testLogger())}
	opts := interactions.ProcessOptions{CompanyID: &companyID, Since: &since, Limit: 1, Offset: 0}

	result, err := p.ProcessBatch(ctx, opts)
	if err != nil {
		t.Fatalf("ProcessBatch() error = %v", err)
	}

	if store.withinTxCalls != 1 || store.lastTx == nil {
		t.Fatalf("WithinTx calls = %d (tx nil=%v), want 1 and non-nil", store.withinTxCalls, store.lastTx == nil)
	}
	wantExec := []string{"SAVEPOINT sp_0", "RELEASE SAVEPOINT sp_0"}
	if got := store.lastTx.execCalls; len(got) != len(wantExec) {
		t.Fatalf("Exec calls = %v, want %v", got, wantExec)
	}

	if result.RecordsProcessed != 1 || result.Errors != 0 {
		t.Fatalf("RecordsProcessed/Errors = %d/%d, want 1/0", result.RecordsProcessed, result.Errors)
	}
	if result.InteractionsCreated != 1 || result.ChunksCreated != 1 || result.JobsEnqueued != 1 {
		t.Fatalf("created/chunks/jobs = %d/%d/%d, want 1/1/1", result.InteractionsCreated, result.ChunksCreated, result.JobsEnqueued)
	}
}
