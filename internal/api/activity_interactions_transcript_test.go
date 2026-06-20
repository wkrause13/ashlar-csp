package api

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
	"github.com/solo-io/customer360/internal/test"
)

type activityInteractionMockQuerier struct {
	db.Querier

	transcriptCalls int
	deleteCalls     int

	upsertInteractionArgs []db.UpsertInteractionParams
	deleteArgs            []pgtype.UUID
	upsertChunkArgs       []db.UpsertInteractionChunkParams
	createChunkJobArgs    []db.CreateChunkJobParams
}

func (m *activityInteractionMockQuerier) GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error) {
	m.transcriptCalls++
	return db.ActivityLogTranscript{
		ActivityLogID:    activityLogID,
		ParsedTranscript: []byte(`[{"speakerId":"Alice","sentences":[{"start":0,"end":14,"text":"Hello transcript world."}]}]`),
		ShortSummary:     pgtype.Text{String: "Short transcript summary.", Valid: true},
	}, nil
}

func (m *activityInteractionMockQuerier) UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error) {
	m.upsertInteractionArgs = append(m.upsertInteractionArgs, arg)
	return db.Interaction{
		ID:             pgtype.UUID{Bytes: [16]byte{9}, Valid: true},
		CompanyID:      arg.CompanyID,
		SourceType:     arg.SourceType,
		SourceRecordID: arg.SourceRecordID,
	}, nil
}

func (m *activityInteractionMockQuerier) DeleteInteractionChunksByInteractionID(ctx context.Context, interactionID pgtype.UUID) error {
	m.deleteCalls++
	m.deleteArgs = append(m.deleteArgs, interactionID)
	return nil
}

func (m *activityInteractionMockQuerier) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	m.upsertChunkArgs = append(m.upsertChunkArgs, arg)
	return db.UpsertInteractionChunkRow{
		ID:            int64(len(m.upsertChunkArgs)),
		InteractionID: arg.InteractionID,
	}, nil
}

func (m *activityInteractionMockQuerier) CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error) {
	m.createChunkJobArgs = append(m.createChunkJobArgs, arg)
	return db.InteractionChunkJob{ChunkID: arg.ChunkID, JobType: arg.JobType}, nil
}

func TestTranscriptActivityLogInteractionCreator_UsesTranscriptChunks(t *testing.T) {
	creator := NewActivityLogInteractionCreator(test.TestLogger(t))
	queries := &activityInteractionMockQuerier{}

	err := creator.CreateFromActivityLog(context.Background(), queries, db.CreateActivityLogRow{
		ID:                pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		CompanyID:         pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		ActivityTypeID:    pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
		Subject:           pgtype.Text{String: "Customer transcript", Valid: true},
		Content:           pgtype.Text{String: "Raw transcript body should not go through TextChunker.", Valid: true},
		ActivityDate:      pgtype.Timestamptz{Time: time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC), Valid: true},
		CustomFieldValues: stampSystemType(nil, transcriptSystemType),
		CreatedByUserID:   pgtype.UUID{Bytes: [16]byte{4}, Valid: true},
	})
	if err != nil {
		t.Fatalf("CreateFromActivityLog() error = %v", err)
	}

	if queries.transcriptCalls != 1 {
		t.Fatalf("GetActivityLogTranscript calls = %d, want 1", queries.transcriptCalls)
	}
	if len(queries.upsertInteractionArgs) != 1 {
		t.Fatalf("UpsertInteraction calls = %d, want 1", len(queries.upsertInteractionArgs))
	}
	if got := queries.upsertInteractionArgs[0].Preview.String; got != "Short transcript summary." {
		t.Fatalf("preview = %q, want short summary", got)
	}
	if queries.deleteCalls != 1 {
		t.Fatalf("DeleteInteractionChunksByInteractionID calls = %d, want 1", queries.deleteCalls)
	}
	if len(queries.upsertChunkArgs) != 2 {
		t.Fatalf("UpsertInteractionChunk calls = %d, want 2", len(queries.upsertChunkArgs))
	}
	if got := queries.upsertChunkArgs[0].ChunkKind; got != string(interactions.ChunkKindSummary) {
		t.Fatalf("chunk[0].kind = %q, want %q", got, interactions.ChunkKindSummary)
	}
	if got := queries.upsertChunkArgs[0].Content; got != "Short transcript summary." {
		t.Fatalf("chunk[0].content = %q, want summary content", got)
	}
	if got := queries.upsertChunkArgs[1].ChunkKind; got != string(interactions.ChunkKindSpeakerTurn) {
		t.Fatalf("chunk[1].kind = %q, want %q", got, interactions.ChunkKindSpeakerTurn)
	}
	if got := queries.upsertChunkArgs[1].Content; got != "Hello transcript world." {
		t.Fatalf("chunk[1].content = %q, want transcript chunk", got)
	}
	if len(queries.createChunkJobArgs) != 2 {
		t.Fatalf("CreateChunkJob calls = %d, want 2", len(queries.createChunkJobArgs))
	}
}

func TestTranscriptActivityLogInteractionCreator_NonTranscriptKeepsGenericChunking(t *testing.T) {
	creator := NewActivityLogInteractionCreator(test.TestLogger(t))
	queries := &activityInteractionMockQuerier{}

	err := creator.CreateFromActivityLog(context.Background(), queries, db.CreateActivityLogRow{
		ID:              pgtype.UUID{Bytes: [16]byte{11}, Valid: true},
		CompanyID:       pgtype.UUID{Bytes: [16]byte{12}, Valid: true},
		ActivityTypeID:  pgtype.UUID{Bytes: [16]byte{13}, Valid: true},
		Subject:         pgtype.Text{String: "Regular note", Valid: true},
		Content:         pgtype.Text{String: "This should stay on the subject plus content generic path.", Valid: true},
		ActivityDate:    pgtype.Timestamptz{Time: time.Date(2024, 3, 1, 11, 0, 0, 0, time.UTC), Valid: true},
		CreatedByUserID: pgtype.UUID{Bytes: [16]byte{14}, Valid: true},
	})
	if err != nil {
		t.Fatalf("CreateFromActivityLog() error = %v", err)
	}

	if queries.transcriptCalls != 0 {
		t.Fatalf("GetActivityLogTranscript calls = %d, want 0", queries.transcriptCalls)
	}
	if queries.deleteCalls != 0 {
		t.Fatalf("DeleteInteractionChunksByInteractionID calls = %d, want 0", queries.deleteCalls)
	}
	if len(queries.upsertChunkArgs) != 1 {
		t.Fatalf("UpsertInteractionChunk calls = %d, want 1", len(queries.upsertChunkArgs))
	}
	if got := queries.upsertChunkArgs[0].ChunkKind; got != string(interactions.ChunkKindFull) {
		t.Fatalf("chunk kind = %q, want %q", got, interactions.ChunkKindFull)
	}
}
