package ai

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

type activityLogJobProcessorMockQuerier struct {
	db.Querier

	activityLog db.GetActivityLogRow
	transcript  db.ActivityLogTranscript

	getActivityLogCalls           int
	getActivityLogTranscriptCalls int
	deleteChunkCalls              int

	upsertInteractionArgs []db.UpsertInteractionParams
	deleteChunkArgs       []pgtype.UUID
	upsertChunkArgs       []db.UpsertInteractionChunkParams
	createChunkJobArgs    []db.CreateChunkJobParams
}

func (m *activityLogJobProcessorMockQuerier) GetActivityLog(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
	m.getActivityLogCalls++
	return m.activityLog, nil
}

func (m *activityLogJobProcessorMockQuerier) GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error) {
	m.getActivityLogTranscriptCalls++
	return m.transcript, nil
}

func (m *activityLogJobProcessorMockQuerier) UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error) {
	m.upsertInteractionArgs = append(m.upsertInteractionArgs, arg)
	return db.Interaction{
		ID:             pgtype.UUID{Bytes: [16]byte{9}, Valid: true},
		CompanyID:      arg.CompanyID,
		SourceType:     arg.SourceType,
		SourceRecordID: arg.SourceRecordID,
	}, nil
}

func (m *activityLogJobProcessorMockQuerier) DeleteInteractionChunksByInteractionID(ctx context.Context, interactionID pgtype.UUID) error {
	m.deleteChunkCalls++
	m.deleteChunkArgs = append(m.deleteChunkArgs, interactionID)
	return nil
}

func (m *activityLogJobProcessorMockQuerier) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	m.upsertChunkArgs = append(m.upsertChunkArgs, arg)
	return db.UpsertInteractionChunkRow{
		ID:            int64(len(m.upsertChunkArgs)),
		InteractionID: arg.InteractionID,
	}, nil
}

func (m *activityLogJobProcessorMockQuerier) CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error) {
	m.createChunkJobArgs = append(m.createChunkJobArgs, arg)
	return db.InteractionChunkJob{ChunkID: arg.ChunkID, JobType: arg.JobType}, nil
}

func testAILogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestTranscriptActivityLogProcessor_ProcessJob_UsesTranscriptChunks(t *testing.T) {
	queries := &activityLogJobProcessorMockQuerier{
		activityLog: db.GetActivityLogRow{
			ID:                     pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
			CompanyID:              pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
			ActivityTypeID:         pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
			Subject:                pgtype.Text{String: "Transcript subject", Valid: true},
			Content:                pgtype.Text{String: "Raw transcript body.", Valid: true},
			ActivityDate:           pgtype.Timestamptz{Time: time.Date(2024, 3, 2, 10, 0, 0, 0, time.UTC), Valid: true},
			CreatedByUserID:        pgtype.UUID{Bytes: [16]byte{4}, Valid: true},
			ActivityTypeSystemType: pgtype.Text{String: "transcript", Valid: true},
		},
		transcript: db.ActivityLogTranscript{
			ParsedTranscript: []byte(`[{"speakerId":"Bob","sentences":[{"start":0,"end":15,"text":"Queued transcript chunk."}]}]`),
			ShortSummary:     pgtype.Text{String: "Queued short summary.", Valid: true},
		},
	}
	processor := &ActivityLogProcessor{queries: queries, logger: testAILogger()}

	err := processor.ProcessJob(context.Background(), db.InteractionJob{
		CompanyID:      pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		SourceType:     "activity_log",
		SourceRecordID: pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
	})
	if err != nil {
		t.Fatalf("ProcessJob() error = %v", err)
	}

	if queries.getActivityLogCalls != 1 {
		t.Fatalf("GetActivityLog calls = %d, want 1", queries.getActivityLogCalls)
	}
	if queries.getActivityLogTranscriptCalls != 1 {
		t.Fatalf("GetActivityLogTranscript calls = %d, want 1", queries.getActivityLogTranscriptCalls)
	}
	if len(queries.upsertInteractionArgs) != 1 {
		t.Fatalf("UpsertInteraction calls = %d, want 1", len(queries.upsertInteractionArgs))
	}
	if got := queries.upsertInteractionArgs[0].Preview.String; got != "Queued short summary." {
		t.Fatalf("preview = %q, want short summary", got)
	}
	if queries.deleteChunkCalls != 1 {
		t.Fatalf("DeleteInteractionChunksByInteractionID calls = %d, want 1", queries.deleteChunkCalls)
	}
	if len(queries.upsertChunkArgs) != 2 {
		t.Fatalf("UpsertInteractionChunk calls = %d, want 2", len(queries.upsertChunkArgs))
	}
	if got := queries.upsertChunkArgs[0].ChunkKind; got != string(interactions.ChunkKindSummary) {
		t.Fatalf("chunk[0].kind = %q, want %q", got, interactions.ChunkKindSummary)
	}
	if got := queries.upsertChunkArgs[1].ChunkKind; got != string(interactions.ChunkKindSpeakerTurn) {
		t.Fatalf("chunk[1].kind = %q, want %q", got, interactions.ChunkKindSpeakerTurn)
	}
	if len(queries.createChunkJobArgs) != 2 {
		t.Fatalf("CreateChunkJob calls = %d, want 2", len(queries.createChunkJobArgs))
	}
}

func TestTranscriptActivityLogProcessor_ProcessJob_NonTranscriptKeepsGenericChunking(t *testing.T) {
	queries := &activityLogJobProcessorMockQuerier{
		activityLog: db.GetActivityLogRow{
			ID:              pgtype.UUID{Bytes: [16]byte{21}, Valid: true},
			CompanyID:       pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
			ActivityTypeID:  pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
			Subject:         pgtype.Text{String: "Regular subject", Valid: true},
			Content:         pgtype.Text{String: "Generic path content stays on TextChunker behavior.", Valid: true},
			ActivityDate:    pgtype.Timestamptz{Time: time.Date(2024, 3, 2, 11, 0, 0, 0, time.UTC), Valid: true},
			CreatedByUserID: pgtype.UUID{Bytes: [16]byte{4}, Valid: true},
		},
	}
	processor := &ActivityLogProcessor{queries: queries, logger: testAILogger()}

	err := processor.ProcessJob(context.Background(), db.InteractionJob{
		CompanyID:      pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		SourceType:     "activity_log",
		SourceRecordID: pgtype.UUID{Bytes: [16]byte{21}, Valid: true},
	})
	if err != nil {
		t.Fatalf("ProcessJob() error = %v", err)
	}

	if queries.getActivityLogTranscriptCalls != 0 {
		t.Fatalf("GetActivityLogTranscript calls = %d, want 0", queries.getActivityLogTranscriptCalls)
	}
	if queries.deleteChunkCalls != 0 {
		t.Fatalf("DeleteInteractionChunksByInteractionID calls = %d, want 0", queries.deleteChunkCalls)
	}
	if len(queries.upsertChunkArgs) != 1 {
		t.Fatalf("UpsertInteractionChunk calls = %d, want 1", len(queries.upsertChunkArgs))
	}
	if got := queries.upsertChunkArgs[0].ChunkKind; got != string(interactions.ChunkKindFull) {
		t.Fatalf("chunk kind = %q, want %q", got, interactions.ChunkKindFull)
	}
}
