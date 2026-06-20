package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
)

// mockEmbeddingService implements EmbeddingService for tests
type mockEmbeddingService struct {
	embedding []float32
	err       error
}

func (m *mockEmbeddingService) Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &ai.EmbeddingResult{Embedding: m.embedding}, nil
}

// mockQuerierForSearchInteractions implements the queries needed for search tests
type mockQuerierForSearchInteractions struct {
	db.Querier
	searchResults      []db.SearchPortfolioInteractionsRow
	searchErr          error
	searchWithScope    []db.SearchPortfolioInteractionsWithScopeRow
	searchWithScopeErr error
}

func (m *mockQuerierForSearchInteractions) SearchPortfolioInteractions(ctx context.Context, params db.SearchPortfolioInteractionsParams) ([]db.SearchPortfolioInteractionsRow, error) {
	if m.searchErr != nil {
		return nil, m.searchErr
	}
	return m.searchResults, nil
}

func (m *mockQuerierForSearchInteractions) SearchPortfolioInteractionsWithScope(ctx context.Context, params db.SearchPortfolioInteractionsWithScopeParams) ([]db.SearchPortfolioInteractionsWithScopeRow, error) {
	if m.searchWithScopeErr != nil {
		return nil, m.searchWithScopeErr
	}
	return m.searchWithScope, nil
}

func TestSearchPortfolioInteractions(t *testing.T) {
	testUUID := pgtype.UUID{}
	testUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	// Create a mock embedding (768 dimensions for Gemini)
	mockEmbed := make([]float32, 768)
	for i := range mockEmbed {
		mockEmbed[i] = 0.1
	}

	tests := []struct {
		name          string
		input         *SearchInteractionsInput
		mockEmbedding []float32
		mockEmbedErr  error
		mockResults   []db.SearchPortfolioInteractionsRow
		mockErr       error
		wantCount     int
		wantFirstName string
		wantQuery     string
		wantErr       bool
	}{
		{
			name:          "successful semantic search",
			input:         &SearchInteractionsInput{Query: "pricing concerns"},
			mockEmbedding: mockEmbed,
			mockResults: []db.SearchPortfolioInteractionsRow{
				{
					ID:                     testUUID,
					Name:                   pgtype.Text{String: "Price Worried Corp", Valid: true},
					HealthStatus:           pgtype.Text{String: "needs_attention", Valid: true},
					Arr:                    numericFromTestFloat(200000),
					Score:                  0.85,
					MatchCount:             3,
					Snippet:                "We're concerned about the pricing increase...",
					BestMatchSource:        "gmail_email",
					BestMatchInteractionID: testUUID,
				},
			},
			wantCount:     1,
			wantFirstName: "Price Worried Corp",
			wantQuery:     "pricing concerns",
			wantErr:       false,
		},
		{
			name:          "search with interaction type filter",
			input:         &SearchInteractionsInput{Query: "competitor", InteractionTypes: []string{"gong_call"}},
			mockEmbedding: mockEmbed,
			mockResults: []db.SearchPortfolioInteractionsRow{
				{
					ID:              testUUID,
					Name:            pgtype.Text{String: "Competitor Mention Corp", Valid: true},
					HealthStatus:    pgtype.Text{String: "healthy", Valid: true},
					Arr:             numericFromTestFloat(300000),
					Score:           0.75,
					MatchCount:      1,
					Snippet:         "They mentioned using a competitor product...",
					BestMatchSource: "gong_call",
				},
			},
			wantCount:     1,
			wantFirstName: "Competitor Mention Corp",
			wantErr:       false,
		},
		{
			name:          "empty results",
			input:         &SearchInteractionsInput{Query: "nonexistent topic"},
			mockEmbedding: mockEmbed,
			mockResults:   []db.SearchPortfolioInteractionsRow{},
			wantCount:     0,
			wantQuery:     "nonexistent topic",
			wantErr:       false,
		},
		{
			name:         "embedding service error",
			input:        &SearchInteractionsInput{Query: "test query"},
			mockEmbedErr: context.DeadlineExceeded,
			wantErr:      true,
		},
		{
			name:          "database error",
			input:         &SearchInteractionsInput{Query: "test query"},
			mockEmbedding: mockEmbed,
			mockErr:       context.DeadlineExceeded,
			wantErr:       true,
		},
		{
			name:    "empty query returns error",
			input:   &SearchInteractionsInput{Query: ""},
			wantErr: true,
		},
		{
			name:          "search with limit",
			input:         &SearchInteractionsInput{Query: "support", Limit: ptrInt(5)},
			mockEmbedding: mockEmbed,
			mockResults: []db.SearchPortfolioInteractionsRow{
				{
					ID:              testUUID,
					Name:            pgtype.Text{String: "Support Case Corp", Valid: true},
					HealthStatus:    pgtype.Text{String: "at_risk", Valid: true},
					Arr:             numericFromTestFloat(150000),
					Score:           0.90,
					MatchCount:      5,
					Snippet:         "Multiple support tickets about...",
					BestMatchSource: "zendesk_comment",
				},
			},
			wantCount:     1,
			wantFirstName: "Support Case Corp",
			wantErr:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQuerier := &mockQuerierForSearchInteractions{
				searchResults: tt.mockResults,
				searchErr:     tt.mockErr,
			}

			mockEmbed := &mockEmbeddingService{
				embedding: tt.mockEmbedding,
				err:       tt.mockEmbedErr,
			}

			handler := NewSearchInteractionsHandler(mockQuerier, mockEmbed, discardLogger())
			result, err := handler.Execute(context.Background(), tt.input)

			if tt.wantErr {
				if err == nil && (result == nil || !result.IsError) {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil || result.Data == nil {
				t.Errorf("expected non-nil result data")
				return
			}

			output, ok := result.Data.(*SearchInteractionsOutput)
			if !ok {
				t.Errorf("expected SearchInteractionsOutput but got %T", result.Data)
				return
			}

			if output.TotalCount != tt.wantCount {
				t.Errorf("totalCount = %d, want %d", output.TotalCount, tt.wantCount)
			}

			if tt.wantQuery != "" && output.SearchQuery != tt.wantQuery {
				t.Errorf("searchQuery = %s, want %s", output.SearchQuery, tt.wantQuery)
			}

			if tt.wantFirstName != "" && len(output.Accounts) > 0 {
				if output.Accounts[0].Name != tt.wantFirstName {
					t.Errorf("first account name = %s, want %s", output.Accounts[0].Name, tt.wantFirstName)
				}
			}
		})
	}
}

func TestSearchPortfolioInteractions_SurfacesAttributionFields(t *testing.T) {
	companyUUID := pgtype.UUID{}
	companyUUID.Scan("550e8400-e29b-41d4-a716-446655440000")
	interactionUUID := pgtype.UUID{}
	interactionUUID.Scan("11111111-1111-1111-1111-111111111111")
	sourceRecordUUID := pgtype.UUID{}
	sourceRecordUUID.Scan("22222222-2222-2222-2222-222222222222")

	mockEmbed := make([]float32, 768)

	t.Run("non-gmail surfaces sourceRecordId", func(t *testing.T) {
		mockQuerier := &mockQuerierForSearchInteractions{
			searchResults: []db.SearchPortfolioInteractionsRow{
				{
					ID:                       companyUUID,
					Name:                     pgtype.Text{String: "Acme", Valid: true},
					Arr:                      numericFromTestFloat(100000),
					Score:                    0.9,
					MatchCount:               1,
					Snippet:                  "snippet",
					BestMatchSource:          "gong_call",
					BestMatchInteractionID:   interactionUUID,
					BestMatchSourceRecordID:  sourceRecordUUID,
					BestMatchConversationKey: pgtype.Text{},
				},
			},
		}
		handler := NewSearchInteractionsHandler(mockQuerier, &mockEmbeddingService{embedding: mockEmbed}, discardLogger())
		result, err := handler.Execute(context.Background(), &SearchInteractionsInput{Query: "anything"})
		if err != nil || result == nil || result.IsError {
			t.Fatalf("unexpected error: err=%v result=%+v", err, result)
		}
		output := result.Data.(*SearchInteractionsOutput)
		if len(output.Accounts) != 1 {
			t.Fatalf("expected 1 account, got %d", len(output.Accounts))
		}
		acct := output.Accounts[0]
		if acct.MatchSourceRecordID != "22222222-2222-2222-2222-222222222222" {
			t.Errorf("matchSourceRecordId = %q, want 22222222-2222-2222-2222-222222222222", acct.MatchSourceRecordID)
		}
		if acct.MatchConversationKey != "" {
			t.Errorf("matchConversationKey = %q, want empty", acct.MatchConversationKey)
		}
		if acct.MatchInteractionID != "11111111-1111-1111-1111-111111111111" {
			t.Errorf("matchInteractionId = %q, want 11111111-1111-1111-1111-111111111111", acct.MatchInteractionID)
		}
	})

	t.Run("gmail surfaces conversationKey", func(t *testing.T) {
		mockQuerier := &mockQuerierForSearchInteractions{
			searchResults: []db.SearchPortfolioInteractionsRow{
				{
					ID:                       companyUUID,
					Name:                     pgtype.Text{String: "Acme", Valid: true},
					Arr:                      numericFromTestFloat(100000),
					Score:                    0.9,
					MatchCount:               1,
					Snippet:                  "snippet",
					BestMatchSource:          "gmail_email",
					BestMatchInteractionID:   interactionUUID,
					BestMatchSourceRecordID:  pgtype.UUID{},
					BestMatchConversationKey: pgtype.Text{String: "conv-key-xyz", Valid: true},
				},
			},
		}
		handler := NewSearchInteractionsHandler(mockQuerier, &mockEmbeddingService{embedding: mockEmbed}, discardLogger())
		result, err := handler.Execute(context.Background(), &SearchInteractionsInput{Query: "anything"})
		if err != nil || result == nil || result.IsError {
			t.Fatalf("unexpected error: err=%v result=%+v", err, result)
		}
		output := result.Data.(*SearchInteractionsOutput)
		if len(output.Accounts) != 1 {
			t.Fatalf("expected 1 account, got %d", len(output.Accounts))
		}
		acct := output.Accounts[0]
		if acct.MatchConversationKey != "conv-key-xyz" {
			t.Errorf("matchConversationKey = %q, want conv-key-xyz", acct.MatchConversationKey)
		}
		if acct.MatchSourceRecordID != "" {
			t.Errorf("matchSourceRecordId = %q, want empty", acct.MatchSourceRecordID)
		}
	})
}

func TestSearchPortfolioInteractions_SurfacesAdditionalMatches(t *testing.T) {
	companyUUID := pgtype.UUID{}
	companyUUID.Scan("550e8400-e29b-41d4-a716-446655440000")
	interactionUUID := pgtype.UUID{}
	interactionUUID.Scan("11111111-1111-1111-1111-111111111111")
	sourceRecordUUID := pgtype.UUID{}
	sourceRecordUUID.Scan("22222222-2222-2222-2222-222222222222")

	additionalJSON := []byte(`[
		{"sourceType":"gmail_email","interactionId":"33333333-3333-3333-3333-333333333333","sourceRecordId":null,"conversationKey":"thread-key-abc","snippet":"Email about pricing","title":"Re: pricing","score":0.78,"occurredAt":"2026-04-15T10:30:00Z"},
		{"sourceType":"zendesk_comment","interactionId":"44444444-4444-4444-4444-444444444444","sourceRecordId":"55555555-5555-5555-5555-555555555555","conversationKey":null,"snippet":"Customer escalated about renewal","title":"Renewal concern","score":0.71,"occurredAt":"2026-04-12T08:15:00Z"}
	]`)

	mockEmbed := make([]float32, 768)
	mockQuerier := &mockQuerierForSearchInteractions{
		searchResults: []db.SearchPortfolioInteractionsRow{
			{
				ID:                       companyUUID,
				Name:                     pgtype.Text{String: "Acme", Valid: true},
				Arr:                      numericFromTestFloat(100000),
				Score:                    0.9,
				MatchCount:               5,
				Snippet:                  "best-match snippet",
				BestMatchSource:          "gong_call",
				BestMatchInteractionID:   interactionUUID,
				BestMatchSourceRecordID:  sourceRecordUUID,
				BestMatchConversationKey: pgtype.Text{},
				AdditionalMatches:        additionalJSON,
			},
		},
	}
	handler := NewSearchInteractionsHandler(mockQuerier, &mockEmbeddingService{embedding: mockEmbed}, discardLogger())
	result, err := handler.Execute(context.Background(), &SearchInteractionsInput{Query: "anything"})
	if err != nil || result == nil || result.IsError {
		t.Fatalf("unexpected error: err=%v result=%+v", err, result)
	}

	output := result.Data.(*SearchInteractionsOutput)
	if len(output.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(output.Accounts))
	}
	acct := output.Accounts[0]
	if len(acct.AdditionalMatches) != 2 {
		t.Fatalf("expected 2 additional matches, got %d", len(acct.AdditionalMatches))
	}

	gmail := acct.AdditionalMatches[0]
	if gmail.SourceType != "gmail_email" || gmail.ConversationKey != "thread-key-abc" || gmail.SourceRecordID != "" {
		t.Errorf("gmail match unexpected: %+v", gmail)
	}
	if gmail.OccurredAt != "2026-04-15" {
		t.Errorf("gmail occurredAt = %q, want 2026-04-15", gmail.OccurredAt)
	}

	zen := acct.AdditionalMatches[1]
	if zen.SourceType != "zendesk_comment" || zen.SourceRecordID != "55555555-5555-5555-5555-555555555555" || zen.ConversationKey != "" {
		t.Errorf("zendesk match unexpected: %+v", zen)
	}
}

func TestParseAdditionalMatches_NilOrInvalidIsNil(t *testing.T) {
	if got := parseAdditionalMatches(nil); got != nil {
		t.Errorf("nil input should yield nil, got %v", got)
	}
	if got := parseAdditionalMatches([]byte("not json")); got != nil {
		t.Errorf("invalid JSON should yield nil, got %v", got)
	}
	if got := parseAdditionalMatches([]byte("[]")); got != nil {
		t.Errorf("empty array should yield nil, got %v", got)
	}
}

// Ensure pgvector import is used
var _ = pgvector.NewVector([]float32{})
