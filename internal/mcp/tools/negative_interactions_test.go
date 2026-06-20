package tools

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockQuerierForNegativeInteractions implements the queries needed for negative interactions tests
type mockQuerierForNegativeInteractions struct {
	db.Querier
	negativeResults []db.GetNegativeInteractionsForInsightsRow
	negativeErr     error
}

func (m *mockQuerierForNegativeInteractions) GetNegativeInteractionsForInsights(ctx context.Context, params db.GetNegativeInteractionsForInsightsParams) ([]db.GetNegativeInteractionsForInsightsRow, error) {
	if m.negativeErr != nil {
		return nil, m.negativeErr
	}
	return m.negativeResults, nil
}

func TestGetNegativeInteractions(t *testing.T) {
	testUUID := pgtype.UUID{}
	testUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	now := time.Now()
	occurredAt := pgtype.Timestamptz{Time: now.AddDate(0, 0, -2), Valid: true}

	tests := []struct {
		name            string
		input           *NegativeInteractionsInput
		mockResults     []db.GetNegativeInteractionsForInsightsRow
		mockErr         error
		wantCount       int
		wantTimeContext string
		wantErr         bool
	}{
		{
			name:  "get negative interactions default 7 days",
			input: &NegativeInteractionsInput{},
			mockResults: []db.GetNegativeInteractionsForInsightsRow{
				{
					InteractionID: testUUID,
					CompanyID:     testUUID,
					CompanyName:   pgtype.Text{String: "Unhappy Corp", Valid: true},
					SourceType:    "gmail_email",
					Sentiment:     pgtype.Float4{Float32: -0.8, Valid: true},
					HealthStatus:  pgtype.Text{String: "at_risk", Valid: true},
					Arr:           numericFromTestFloat(200000),
					Title:         pgtype.Text{String: "Complaint about service", Valid: true},
					Preview:       pgtype.Text{String: "We are very disappointed with...", Valid: true},
					OccurredAt:    occurredAt,
				},
			},
			wantCount:       1,
			wantTimeContext: "last 7 days",
			wantErr:         false,
		},
		{
			name:  "get negative interactions custom days",
			input: &NegativeInteractionsInput{DaysAgo: ptrInt(30)},
			mockResults: []db.GetNegativeInteractionsForInsightsRow{
				{
					InteractionID: testUUID,
					CompanyID:     testUUID,
					CompanyName:   pgtype.Text{String: "Concerned Corp", Valid: true},
					SourceType:    "gong_call",
					Sentiment:     pgtype.Float4{Float32: -0.6, Valid: true},
					OccurredAt:    occurredAt,
				},
				{
					InteractionID: testUUID,
					CompanyID:     testUUID,
					CompanyName:   pgtype.Text{String: "Upset Inc", Valid: true},
					SourceType:    "zendesk_comment",
					Sentiment:     pgtype.Float4{Float32: -0.9, Valid: true},
					OccurredAt:    occurredAt,
				},
			},
			wantCount:       2,
			wantTimeContext: "last 30 days",
			wantErr:         false,
		},
		{
			name:            "no negative interactions found",
			input:           &NegativeInteractionsInput{DaysAgo: ptrInt(7)},
			mockResults:     []db.GetNegativeInteractionsForInsightsRow{},
			wantCount:       0,
			wantTimeContext: "last 7 days",
			wantErr:         false,
		},
		{
			name:    "database error",
			input:   &NegativeInteractionsInput{},
			mockErr: context.DeadlineExceeded,
			wantErr: true,
		},
		{
			name:  "filter by my accounts",
			input: &NegativeInteractionsInput{IsMyAccounts: ptrBool(true)},
			mockResults: []db.GetNegativeInteractionsForInsightsRow{
				{
					InteractionID: testUUID,
					CompanyID:     testUUID,
					CompanyName:   pgtype.Text{String: "My Unhappy Account", Valid: true},
					SourceType:    "gmail_email",
					Sentiment:     pgtype.Float4{Float32: -0.7, Valid: true},
					OccurredAt:    occurredAt,
				},
			},
			wantCount:       1,
			wantTimeContext: "last 7 days",
			wantErr:         false,
		},
		{
			name:  "with custom limit",
			input: &NegativeInteractionsInput{Limit: ptrInt(5)},
			mockResults: []db.GetNegativeInteractionsForInsightsRow{
				{
					InteractionID: testUUID,
					CompanyID:     testUUID,
					CompanyName:   pgtype.Text{String: "Test Corp", Valid: true},
					SourceType:    "gmail_email",
					Sentiment:     pgtype.Float4{Float32: -0.5, Valid: true},
					OccurredAt:    occurredAt,
				},
			},
			wantCount:       1,
			wantTimeContext: "last 7 days",
			wantErr:         false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQuerier := &mockQuerierForNegativeInteractions{
				negativeResults: tt.mockResults,
				negativeErr:     tt.mockErr,
			}

			// Create context with user for "my accounts" tests
			ctx := context.Background()
			handler := NewNegativeInteractionsHandler(mockQuerier, nil)

			// If testing my_accounts, we need to set user context
			if tt.input.IsMyAccounts != nil && *tt.input.IsMyAccounts {
				handler.SetUserContext("user-123", "Sarah Chen")
			}

			result, err := handler.Execute(ctx, tt.input)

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

			output, ok := result.Data.(*NegativeInteractionsOutput)
			if !ok {
				t.Errorf("expected NegativeInteractionsOutput but got %T", result.Data)
				return
			}

			if output.TotalCount != tt.wantCount {
				t.Errorf("totalCount = %d, want %d", output.TotalCount, tt.wantCount)
			}

			if tt.wantTimeContext != "" && output.TimeContext != tt.wantTimeContext {
				t.Errorf("timeContext = %s, want %s", output.TimeContext, tt.wantTimeContext)
			}
		})
	}
}

// Helper function for creating bool pointers
func ptrBool(b bool) *bool {
	return &b
}

func TestGetNegativeInteractions_SurfacesAttributionFields(t *testing.T) {
	interactionUUID := pgtype.UUID{}
	interactionUUID.Scan("11111111-1111-1111-1111-111111111111")
	sourceRecordUUID := pgtype.UUID{}
	sourceRecordUUID.Scan("22222222-2222-2222-2222-222222222222")
	companyUUID := pgtype.UUID{}
	companyUUID.Scan("550e8400-e29b-41d4-a716-446655440000")
	occurredAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}

	rows := []db.GetNegativeInteractionsForInsightsRow{
		{
			InteractionID:   interactionUUID,
			SourceRecordID:  sourceRecordUUID,
			ConversationKey: pgtype.Text{},
			CompanyID:       companyUUID,
			CompanyName:     pgtype.Text{String: "Frustrated Corp", Valid: true},
			SourceType:      "gong_call",
			Sentiment:       pgtype.Float4{Float32: -0.7, Valid: true},
			OccurredAt:      occurredAt,
		},
		{
			InteractionID:   interactionUUID,
			SourceRecordID:  pgtype.UUID{},
			ConversationKey: pgtype.Text{String: "thread-key-abc", Valid: true},
			CompanyID:       companyUUID,
			CompanyName:     pgtype.Text{String: "Email Worried Inc", Valid: true},
			SourceType:      "gmail_email",
			Sentiment:       pgtype.Float4{Float32: -0.6, Valid: true},
			OccurredAt:      occurredAt,
		},
	}

	mockQuerier := &mockQuerierForNegativeInteractions{negativeResults: rows}
	handler := NewNegativeInteractionsHandler(mockQuerier, nil)

	result, err := handler.Execute(context.Background(), &NegativeInteractionsInput{})
	if err != nil || result == nil || result.IsError {
		t.Fatalf("unexpected error: err=%v result=%+v", err, result)
	}

	output, ok := result.Data.(*NegativeInteractionsOutput)
	if !ok {
		t.Fatalf("expected NegativeInteractionsOutput, got %T", result.Data)
	}
	if len(output.Interactions) != 2 {
		t.Fatalf("expected 2 interactions, got %d", len(output.Interactions))
	}

	gongCall := output.Interactions[0]
	if gongCall.SourceRecordID != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("gong_call sourceRecordId = %q, want 22222222-2222-2222-2222-222222222222", gongCall.SourceRecordID)
	}
	if gongCall.ConversationKey != "" {
		t.Errorf("gong_call conversationKey = %q, want empty", gongCall.ConversationKey)
	}

	gmailEmail := output.Interactions[1]
	if gmailEmail.ConversationKey != "thread-key-abc" {
		t.Errorf("gmail_email conversationKey = %q, want thread-key-abc", gmailEmail.ConversationKey)
	}
	if gmailEmail.SourceRecordID != "" {
		t.Errorf("gmail_email sourceRecordId = %q, want empty", gmailEmail.SourceRecordID)
	}
}
