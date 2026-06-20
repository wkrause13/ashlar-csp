package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type mockGoalActivityLinkQuerier struct {
	db.Querier

	ListGoalSummariesByCompanyAndIDsFn func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error)
	ListGoalLinksBySourceRecordFn      func(ctx context.Context, arg db.ListGoalLinksBySourceRecordParams) ([]db.ListGoalLinksBySourceRecordRow, error)
	ListGoalLinksByConversationKeyFn   func(ctx context.Context, arg db.ListGoalLinksByConversationKeyParams) ([]db.ListGoalLinksByConversationKeyRow, error)
	ClearGoalLinksBySourceRecordFn     func(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error
	ClearGoalLinksByConversationKeyFn  func(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error
	AddGoalActivityLinkFn              func(ctx context.Context, arg db.AddGoalActivityLinkParams) error
}

func (m *mockGoalActivityLinkQuerier) ListGoalSummariesByCompanyAndIDs(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
	if m.ListGoalSummariesByCompanyAndIDsFn != nil {
		return m.ListGoalSummariesByCompanyAndIDsFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockGoalActivityLinkQuerier) ListGoalLinksBySourceRecord(ctx context.Context, arg db.ListGoalLinksBySourceRecordParams) ([]db.ListGoalLinksBySourceRecordRow, error) {
	if m.ListGoalLinksBySourceRecordFn != nil {
		return m.ListGoalLinksBySourceRecordFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockGoalActivityLinkQuerier) ListGoalLinksByConversationKey(ctx context.Context, arg db.ListGoalLinksByConversationKeyParams) ([]db.ListGoalLinksByConversationKeyRow, error) {
	if m.ListGoalLinksByConversationKeyFn != nil {
		return m.ListGoalLinksByConversationKeyFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockGoalActivityLinkQuerier) ClearGoalLinksBySourceRecord(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error {
	if m.ClearGoalLinksBySourceRecordFn != nil {
		return m.ClearGoalLinksBySourceRecordFn(ctx, arg)
	}
	return nil
}

func (m *mockGoalActivityLinkQuerier) ClearGoalLinksByConversationKey(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error {
	if m.ClearGoalLinksByConversationKeyFn != nil {
		return m.ClearGoalLinksByConversationKeyFn(ctx, arg)
	}
	return nil
}

func (m *mockGoalActivityLinkQuerier) AddGoalActivityLink(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
	if m.AddGoalActivityLinkFn != nil {
		return m.AddGoalActivityLinkFn(ctx, arg)
	}
	return nil
}

func TestHandleReplaceGoalActivityLinksForEmailThread(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	addCalls := 0
	cleared := false

	mock := &mockGoalActivityLinkQuerier{
		ListGoalSummariesByCompanyAndIDsFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Drive expansion",
					Status:    "on_track",
				},
			}, nil
		},
		ClearGoalLinksByConversationKeyFn: func(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error {
			if uuidToString(arg.CompanyID) != uuidToString(companyID) {
				t.Fatalf("unexpected company id: %s", uuidToString(arg.CompanyID))
			}
			if arg.SourceType != "gmail_email" {
				t.Fatalf("unexpected source type: %s", arg.SourceType)
			}
			if !arg.ConversationKey.Valid || arg.ConversationKey.String != "thread-123" {
				t.Fatalf("unexpected conversation key: %#v", arg.ConversationKey)
			}
			cleared = true
			return nil
		},
		AddGoalActivityLinkFn: func(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
			if arg.SourceType != "gmail_email" {
				t.Fatalf("unexpected source type: %s", arg.SourceType)
			}
			if !arg.ConversationKey.Valid || arg.ConversationKey.String != "thread-123" {
				t.Fatalf("unexpected conversation key: %#v", arg.ConversationKey)
			}
			if arg.SourceRecordID.Valid {
				t.Fatalf("expected sourceRecordID to be empty for email thread link")
			}
			addCalls++
			return nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPut, "/api/companies/01000000-0000-0000-0000-000000000000/goal-activity-links", bytes.NewBufferString(`{"sourceType":"gmail_email","conversationKey":"thread-123","goalIds":["02000000-0000-0000-0000-000000000000"]}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleReplaceGoalActivityLinks(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if !cleared {
		t.Fatal("expected existing email-thread links to be cleared")
	}
	if addCalls != 1 {
		t.Fatalf("expected one added link, got %d", addCalls)
	}

	var payload map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	goals, ok := payload["goals"].([]any)
	if !ok || len(goals) != 1 {
		t.Fatalf("expected response goals, got %#v", payload)
	}
}

func TestHandleReplaceGoalActivityLinksWithAttributionMetadata(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	gongCallID := goalTestUUID(3)
	addCalls := 0

	mock := &mockGoalActivityLinkQuerier{
		ListGoalSummariesByCompanyAndIDsFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Production adoption",
					Status:    "on_track",
				},
			}, nil
		},
		AddGoalActivityLinkFn: func(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
			if uuidToString(arg.GoalID) != uuidToString(goalID) {
				t.Fatalf("unexpected goal id: %s", uuidToString(arg.GoalID))
			}
			if uuidToString(arg.SourceRecordID) != uuidToString(gongCallID) {
				t.Fatalf("unexpected source record id: %s", uuidToString(arg.SourceRecordID))
			}
			if !arg.Rationale.Valid || arg.Rationale.String != "Call confirmed production rollout blockers." {
				t.Fatalf("unexpected rationale: %#v", arg.Rationale)
			}
			if arg.EvidenceStrength != "high" {
				t.Fatalf("unexpected evidence strength: %s", arg.EvidenceStrength)
			}
			addCalls++
			return nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"sourceType":"gong_call","sourceRecordId":"03000000-0000-0000-0000-000000000000","goalAttributions":[{"goalId":"02000000-0000-0000-0000-000000000000","rationale":"Call confirmed production rollout blockers.","evidenceStrength":"high"}]}`
	req := httptest.NewRequest(http.MethodPut, "/api/companies/01000000-0000-0000-0000-000000000000/goal-activity-links", bytes.NewBufferString(body))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleReplaceGoalActivityLinks(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if addCalls != 1 {
		t.Fatalf("expected one added link, got %d", addCalls)
	}

	var payload map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	goals, ok := payload["goals"].([]any)
	if !ok || len(goals) != 1 {
		t.Fatalf("expected response goals, got %#v", payload)
	}
	goal, ok := goals[0].(map[string]any)
	if !ok {
		t.Fatalf("expected linked goal object, got %#v", goals[0])
	}
	if goal["rationale"] != "Call confirmed production rollout blockers." {
		t.Fatalf("unexpected rationale in response: %#v", goal)
	}
	if goal["evidenceStrength"] != "high" {
		t.Fatalf("unexpected evidence strength in response: %#v", goal)
	}
}

func TestHandleListGoalActivityLinksBySourceRecord(t *testing.T) {
	companyID := goalTestUUID(1)
	gongCallID := goalTestUUID(2)
	goalID := goalTestUUID(3)

	mock := &mockGoalActivityLinkQuerier{
		ListGoalLinksBySourceRecordFn: func(ctx context.Context, arg db.ListGoalLinksBySourceRecordParams) ([]db.ListGoalLinksBySourceRecordRow, error) {
			if uuidToString(arg.CompanyID) != uuidToString(companyID) {
				t.Fatalf("unexpected company id: %s", uuidToString(arg.CompanyID))
			}
			if arg.SourceType != "gong_call" {
				t.Fatalf("unexpected source type: %s", arg.SourceType)
			}
			if uuidToString(arg.SourceRecordID) != uuidToString(gongCallID) {
				t.Fatalf("unexpected source record id: %s", uuidToString(arg.SourceRecordID))
			}
			return []db.ListGoalLinksBySourceRecordRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Improve adoption",
					Status:    "at_risk",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/goal-activity-links?sourceType=gong_call&sourceRecordId=02000000-0000-0000-0000-000000000000", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleListGoalActivityLinks(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	goals, ok := payload["goals"].([]any)
	if !ok || len(goals) != 1 {
		t.Fatalf("expected one linked goal, got %#v", payload)
	}
}

func TestHandleListGoalActivityLinksReturnsAttributionMetadata(t *testing.T) {
	companyID := goalTestUUID(1)
	gongCallID := goalTestUUID(2)
	goalID := goalTestUUID(3)

	mock := &mockGoalActivityLinkQuerier{
		ListGoalLinksBySourceRecordFn: func(ctx context.Context, arg db.ListGoalLinksBySourceRecordParams) ([]db.ListGoalLinksBySourceRecordRow, error) {
			if uuidToString(arg.SourceRecordID) != uuidToString(gongCallID) {
				t.Fatalf("unexpected source record id: %s", uuidToString(arg.SourceRecordID))
			}
			return []db.ListGoalLinksBySourceRecordRow{
				{
					ID:               goalID,
					CompanyID:        companyID,
					Title:            "Improve adoption",
					Status:           "at_risk",
					Rationale:        test.NewValidText("Ticket history shows recurring rollout blocker."),
					EvidenceStrength: "medium",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/goal-activity-links?sourceType=gong_call&sourceRecordId=02000000-0000-0000-0000-000000000000", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleListGoalActivityLinks(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	goals, ok := payload["goals"].([]any)
	if !ok || len(goals) != 1 {
		t.Fatalf("expected one linked goal, got %#v", payload)
	}
	goal, ok := goals[0].(map[string]any)
	if !ok {
		t.Fatalf("expected linked goal object, got %#v", goals[0])
	}
	if goal["rationale"] != "Ticket history shows recurring rollout blocker." {
		t.Fatalf("unexpected rationale: %#v", goal)
	}
	if goal["evidenceStrength"] != "medium" {
		t.Fatalf("unexpected evidence strength: %#v", goal)
	}
}
