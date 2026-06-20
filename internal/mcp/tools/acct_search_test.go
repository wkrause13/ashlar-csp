package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockQuerierForAcctSearch struct {
	db.Querier
	results []db.HybridSearchChunksRow
	err     error
}

func (m *mockQuerierForAcctSearch) HybridSearchChunks(ctx context.Context, params db.HybridSearchChunksParams) ([]db.HybridSearchChunksRow, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.results, nil
}

func TestGetAccountInteractions_SurfacesAttributionFields(t *testing.T) {
	sourceRecordUUID := pgtype.UUID{}
	sourceRecordUUID.Scan("22222222-2222-2222-2222-222222222222")
	companyUUID := pgtype.UUID{}
	companyUUID.Scan("550e8400-e29b-41d4-a716-446655440000")
	occurredAt := pgtype.Timestamptz{}

	mockEmbed := make([]float32, 768)

	t.Run("non-gmail surfaces sourceRecordId", func(t *testing.T) {
		mockQuerier := &mockQuerierForAcctSearch{
			results: []db.HybridSearchChunksRow{
				{
					ID:              1,
					CompanyID:       companyUUID,
					SourceType:      "gong_call",
					SourceRecordID:  sourceRecordUUID,
					ConversationKey: pgtype.Text{},
					OccurredAt:      occurredAt,
					Title:           pgtype.Text{String: "Call notes", Valid: true},
					Content:         "Discussion about pricing",
					Score:           0.9,
				},
			},
		}
		handler := NewAcctSearchHandler(mockQuerier, &mockEmbeddingService{embedding: mockEmbed}, discardLogger())
		result, err := handler.Execute(context.Background(), &AcctSearchInput{
			CompanyID: "550e8400-e29b-41d4-a716-446655440000",
			Query:     "pricing",
		})
		if err != nil || result == nil || result.IsError {
			t.Fatalf("unexpected error: err=%v result=%+v", err, result)
		}
		output := result.Data.(*AcctSearchOutput)
		if len(output.Results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(output.Results))
		}
		chunk := output.Results[0]
		if chunk.SourceRecordID != "22222222-2222-2222-2222-222222222222" {
			t.Errorf("sourceRecordId = %q, want 22222222-2222-2222-2222-222222222222", chunk.SourceRecordID)
		}
		if chunk.ConversationKey != "" {
			t.Errorf("conversationKey = %q, want empty", chunk.ConversationKey)
		}
	})

	t.Run("gmail surfaces conversationKey", func(t *testing.T) {
		mockQuerier := &mockQuerierForAcctSearch{
			results: []db.HybridSearchChunksRow{
				{
					ID:              2,
					CompanyID:       companyUUID,
					SourceType:      "gmail_email",
					SourceRecordID:  pgtype.UUID{},
					ConversationKey: pgtype.Text{String: "thread-key-abc", Valid: true},
					OccurredAt:      occurredAt,
					Title:           pgtype.Text{String: "Re: pricing", Valid: true},
					Content:         "Email thread content",
					Score:           0.85,
				},
			},
		}
		handler := NewAcctSearchHandler(mockQuerier, &mockEmbeddingService{embedding: mockEmbed}, discardLogger())
		result, err := handler.Execute(context.Background(), &AcctSearchInput{
			CompanyID: "550e8400-e29b-41d4-a716-446655440000",
			Query:     "pricing",
		})
		if err != nil || result == nil || result.IsError {
			t.Fatalf("unexpected error: err=%v result=%+v", err, result)
		}
		output := result.Data.(*AcctSearchOutput)
		if len(output.Results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(output.Results))
		}
		chunk := output.Results[0]
		if chunk.ConversationKey != "thread-key-abc" {
			t.Errorf("conversationKey = %q, want thread-key-abc", chunk.ConversationKey)
		}
		if chunk.SourceRecordID != "" {
			t.Errorf("sourceRecordId = %q, want empty", chunk.SourceRecordID)
		}
	})
}
