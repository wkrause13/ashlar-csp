package api

import (
	"encoding/json"
	"testing"
)

func TestInsightsStreamRequest_JSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected InsightsStreamRequest
	}{
		{
			name:  "basic message",
			input: `{"message": "Show me my accounts"}`,
			expected: InsightsStreamRequest{
				Message: "Show me my accounts",
			},
		},
		{
			name:  "message with history",
			input: `{"message": "And the at-risk ones?", "history": [{"role": "user", "content": "Show me my accounts"}, {"role": "assistant", "content": "You have 147 accounts."}]}`,
			expected: InsightsStreamRequest{
				Message: "And the at-risk ones?",
				History: []InsightsConversationMessage{
					{Role: "user", Content: "Show me my accounts"},
					{Role: "assistant", Content: "You have 147 accounts."},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got InsightsStreamRequest
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}
			if got.Message != tt.expected.Message {
				t.Errorf("Message = %q, want %q", got.Message, tt.expected.Message)
			}
			if len(got.History) != len(tt.expected.History) {
				t.Errorf("History length = %d, want %d", len(got.History), len(tt.expected.History))
			}
		})
	}
}

func TestInsightsStreamAccount_JSON(t *testing.T) {
	account := InsightsStreamAccount{
		ID:           "uuid-123",
		Name:         "Acme Corp",
		ARR:          100000.50,
		Health:       "healthy",
		RenewalDate:  "2026-06-15",
		MatchContext: "mentioned API performance",
	}

	data, err := json.Marshal(account)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var got InsightsStreamAccount
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if got.ID != account.ID {
		t.Errorf("ID = %q, want %q", got.ID, account.ID)
	}
	if got.Name != account.Name {
		t.Errorf("Name = %q, want %q", got.Name, account.Name)
	}
	if got.ARR != account.ARR {
		t.Errorf("ARR = %f, want %f", got.ARR, account.ARR)
	}
	if got.Health != account.Health {
		t.Errorf("Health = %q, want %q", got.Health, account.Health)
	}
}
