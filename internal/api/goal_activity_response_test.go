package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

func TestGoalListResponseIncludesActivitiesField(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	otherGoalID := goalTestUUID(3)
	emailID := goalTestUUID(4)
	ts := goalTestTimestamp()

	mock := &mockGoalQuerier{
		ListCompanyGoalsFn: func(ctx context.Context, id pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
			return []db.ListCompanyGoalsRow{
				{
					ID:          goalID,
					CompanyID:   companyID,
					Title:       "Primary goal",
					Status:      "on_track",
					OwnerUserID: goalTestUUID(9),
					OwnerName:   test.NewValidText("Owner One"),
					CreatedAt:   ts,
					UpdatedAt:   ts,
				},
			}, nil
		},
		ListTasksByCompanyWithDetailsFn: func(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
			return nil, nil
		},
		ListGoalLinkedActivitiesFn: func(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error) {
			return []db.ListGoalLinkedActivitiesByCompanyRow{
				{
					GoalID:           goalID,
					SourceType:       "gmail_email",
					SourceRecordID:   emailID,
					ConversationKey:  test.NewValidText("thread-123"),
					Rationale:        test.NewValidText("Follow-up confirms the customer accepted next steps for the goal."),
					EvidenceStrength: "high",
					Title:            "QBR follow-up",
					Preview:          "Sent recap and next steps",
					ActivityDate:     test.NewValidTimestamptz(ts.Time),
				},
				{
					GoalID:         otherGoalID,
					SourceType:     "gong_call",
					SourceRecordID: goalTestUUID(5),
					Title:          "Unrelated",
					ActivityDate:   test.NewValidTimestamptz(ts.Time),
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/goals", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleListCompanyGoals(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload []map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload) != 1 {
		t.Fatalf("expected one goal, got %d", len(payload))
	}
	activities, ok := payload[0]["activities"].([]any)
	if !ok {
		t.Fatalf("expected goal response to include activities field, got %#v", payload[0])
	}
	if len(activities) != 1 {
		t.Fatalf("expected one linked activity for the goal, got %#v", activities)
	}
	activity, ok := activities[0].(map[string]any)
	if !ok {
		t.Fatalf("expected linked activity object, got %#v", activities[0])
	}
	if activity["sourceType"] != "gmail_email" {
		t.Fatalf("expected sourceType gmail_email, got %#v", activity["sourceType"])
	}
	if activity["conversationKey"] != "thread-123" {
		t.Fatalf("expected conversationKey thread-123, got %#v", activity["conversationKey"])
	}
	if activity["title"] != "QBR follow-up" {
		t.Fatalf("expected title QBR follow-up, got %#v", activity["title"])
	}
	if activity["rationale"] != "Follow-up confirms the customer accepted next steps for the goal." {
		t.Fatalf("expected attribution rationale, got %#v", activity["rationale"])
	}
	if activity["evidenceStrength"] != "high" {
		t.Fatalf("expected evidence strength high, got %#v", activity["evidenceStrength"])
	}
}
