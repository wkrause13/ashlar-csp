package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockGoalQuerier struct {
	db.Querier
	createFn             func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error)
	updateFn             func(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error)
	listFn               func(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error)
	summariesFn          func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error)
	clearBySourceFn      func(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error
	clearByConvFn        func(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error
	addLinkFn            func(ctx context.Context, arg db.AddGoalActivityLinkParams) error
	addLinkCalls         []db.AddGoalActivityLinkParams
	getTicketByCommentFn func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
}

func (m *mockGoalQuerier) CreateAccountGoal(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
	return m.createFn(ctx, arg)
}
func (m *mockGoalQuerier) UpdateAccountGoal(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error) {
	return m.updateFn(ctx, arg)
}
func (m *mockGoalQuerier) ListCompanyGoals(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
	return m.listFn(ctx, companyID)
}
func (m *mockGoalQuerier) ListGoalSummariesByCompanyAndIDs(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
	return m.summariesFn(ctx, arg)
}
func (m *mockGoalQuerier) ClearGoalLinksBySourceRecord(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error {
	return m.clearBySourceFn(ctx, arg)
}
func (m *mockGoalQuerier) ClearGoalLinksByConversationKey(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error {
	return m.clearByConvFn(ctx, arg)
}
func (m *mockGoalQuerier) AddGoalActivityLink(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
	m.addLinkCalls = append(m.addLinkCalls, arg)
	return m.addLinkFn(ctx, arg)
}
func (m *mockGoalQuerier) GetTicketIDByCommentID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.getTicketByCommentFn == nil {
		return pgtype.UUID{}, nil
	}
	return m.getTicketByCommentFn(ctx, id)
}

func mustUUID(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("scan uuid %q: %v", s, err)
	}
	return id
}

func TestCreateGoalHandler_Validation(t *testing.T) {
	h := NewCreateGoalHandler(&mockGoalQuerier{}, nil)

	t.Run("missing company_id", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &CreateGoalInput{Title: "X"})
		if !res.IsError || res.Error != "company_id is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("missing title", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &CreateGoalInput{CompanyID: "00000000-0000-0000-0000-000000000001"})
		if !res.IsError || res.Error != "title is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("invalid priority", func(t *testing.T) {
		ownerID := mustUUID(t, "00000000-0000-0000-0000-00000000aaaa")
		h.SetUserID(ownerID)
		bad := "extreme"
		res, _ := h.Execute(context.Background(), &CreateGoalInput{
			CompanyID: "00000000-0000-0000-0000-000000000001",
			Title:     "Reduce escalations",
			Priority:  &bad,
		})
		if !res.IsError || res.Error != "invalid priority" {
			t.Fatalf("unexpected: %#v", res)
		}
	})
}

func TestCreateGoalHandler_Success(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	ownerID := mustUUID(t, "00000000-0000-0000-0000-00000000aaaa")
	goalID := mustUUID(t, "00000000-0000-0000-0000-00000000bbbb")

	var capturedParams db.CreateAccountGoalParams
	queries := &mockGoalQuerier{
		createFn: func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			capturedParams = arg
			return db.CreateAccountGoalRow{
				ID:                goalID,
				CompanyID:         arg.CompanyID,
				Title:             arg.Title,
				GoalStatement:     arg.GoalStatement,
				WhyThisMatters:    arg.WhyThisMatters,
				EvidenceSummary:   arg.EvidenceSummary,
				SuccessIndicators: arg.SuccessIndicators,
				Priority:          arg.Priority,
				Status:            arg.Status,
				OwnerUserID:       arg.OwnerUserID,
				OwnerName:         pgtype.Text{String: "Owner One", Valid: true},
			}, nil
		},
	}

	h := NewCreateGoalHandler(queries, nil)
	h.SetUserID(ownerID)

	priority := "high"
	stmt := "Enable production rollout."
	res, err := h.Execute(context.Background(), &CreateGoalInput{
		CompanyID:         uuidToString(companyID),
		Title:             "Production adoption",
		GoalStatement:     &stmt,
		Priority:          &priority,
		SuccessIndicators: []string{"Cutover complete", "  "},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Error)
	}

	if capturedParams.Priority != "high" {
		t.Fatalf("priority: got %q want high", capturedParams.Priority)
	}
	if capturedParams.Title != "Production adoption" {
		t.Fatalf("title: got %q", capturedParams.Title)
	}
	if uuidToString(capturedParams.OwnerUserID) != uuidToString(ownerID) {
		t.Fatalf("owner not propagated: got %s", uuidToString(capturedParams.OwnerUserID))
	}
	if string(capturedParams.SuccessIndicators) != `["Cutover complete"]` {
		t.Fatalf("indicators normalization: got %s", string(capturedParams.SuccessIndicators))
	}

	out, ok := res.Data.(*CreateGoalOutput)
	if !ok {
		t.Fatalf("unexpected result data type: %T", res.Data)
	}
	if out.Goal.ID != uuidToString(goalID) {
		t.Fatalf("goal id: got %s", out.Goal.ID)
	}
	if out.Goal.Priority != "high" {
		t.Fatalf("goal priority: got %s", out.Goal.Priority)
	}
}

func TestAttributeGoalActivityHandler_ReplacesAndLinks(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	goalID := mustUUID(t, "00000000-0000-0000-0000-000000000010")
	callID := mustUUID(t, "00000000-0000-0000-0000-000000000020")
	userID := mustUUID(t, "00000000-0000-0000-0000-0000000000aa")

	cleared := false
	queries := &mockGoalQuerier{
		summariesFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{ID: goalID, CompanyID: arg.CompanyID, Title: "Production adoption", Status: "on_track"},
			}, nil
		},
		clearBySourceFn: func(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error {
			cleared = true
			if uuidToString(arg.SourceRecordID) != uuidToString(callID) {
				t.Fatalf("unexpected source record: %s", uuidToString(arg.SourceRecordID))
			}
			return nil
		},
		addLinkFn: func(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
			return nil
		},
	}

	h := NewAttributeGoalActivityHandler(queries, nil)
	h.SetUserID(userID)

	rationale := "Call confirmed production rollout blockers."
	strength := "high"
	sourceID := uuidToString(callID)
	res, err := h.Execute(context.Background(), &AttributeGoalActivityInput{
		CompanyID:      uuidToString(companyID),
		SourceType:     "gong_call",
		SourceRecordID: &sourceID,
		GoalAttributions: []GoalAttributionItem{
			{GoalID: uuidToString(goalID), Rationale: &rationale, EvidenceStrength: &strength},
		},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if !cleared {
		t.Fatal("expected existing links to be cleared before adding new ones")
	}

	if len(queries.addLinkCalls) != 1 {
		t.Fatalf("expected 1 AddGoalActivityLink call, got %d", len(queries.addLinkCalls))
	}
	call := queries.addLinkCalls[0]
	if uuidToString(call.GoalID) != uuidToString(goalID) {
		t.Fatalf("linked goal: got %s", uuidToString(call.GoalID))
	}
	if call.EvidenceStrength != "high" {
		t.Fatalf("evidence strength: got %s", call.EvidenceStrength)
	}
	if !call.Rationale.Valid || call.Rationale.String != rationale {
		t.Fatalf("rationale: got %#v", call.Rationale)
	}
	if uuidToString(call.CreatedByUserID) != uuidToString(userID) {
		t.Fatalf("attribution user: got %s", uuidToString(call.CreatedByUserID))
	}

	out, ok := res.Data.(*AttributeGoalActivityOutput)
	if !ok {
		t.Fatalf("unexpected result data type: %T", res.Data)
	}
	if out.AttributionCount != 1 || out.SourceType != "gong_call" {
		t.Fatalf("output: %#v", out)
	}
	if out.AttributedGoals[0].EvidenceStrength != "high" {
		t.Fatalf("output evidence: got %s", out.AttributedGoals[0].EvidenceStrength)
	}
}

func TestAttributeGoalActivityHandler_TranslatesZendeskCommentToTicket(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	goalID := mustUUID(t, "00000000-0000-0000-0000-000000000010")
	commentID := mustUUID(t, "00000000-0000-0000-0000-0000000000c0")
	ticketID := mustUUID(t, "00000000-0000-0000-0000-0000000000a0")

	var lookupCalled bool
	queries := &mockGoalQuerier{
		summariesFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{ID: goalID, CompanyID: arg.CompanyID, Title: "Cut ticket volume", Status: "on_track"},
			}, nil
		},
		clearBySourceFn: func(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error {
			if arg.SourceType != "zendesk_ticket" {
				t.Fatalf("clear source_type = %q, want zendesk_ticket", arg.SourceType)
			}
			if uuidToString(arg.SourceRecordID) != uuidToString(ticketID) {
				t.Fatalf("clear source_record_id = %s, want %s", uuidToString(arg.SourceRecordID), uuidToString(ticketID))
			}
			return nil
		},
		addLinkFn: func(ctx context.Context, arg db.AddGoalActivityLinkParams) error { return nil },
		getTicketByCommentFn: func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
			lookupCalled = true
			if uuidToString(id) != uuidToString(commentID) {
				t.Fatalf("lookup called with %s, want %s", uuidToString(id), uuidToString(commentID))
			}
			return ticketID, nil
		},
	}

	h := NewAttributeGoalActivityHandler(queries, nil)

	commentSourceID := uuidToString(commentID)
	res, err := h.Execute(context.Background(), &AttributeGoalActivityInput{
		CompanyID:      uuidToString(companyID),
		SourceType:     "zendesk_comment",
		SourceRecordID: &commentSourceID,
		GoalAttributions: []GoalAttributionItem{
			{GoalID: uuidToString(goalID)},
		},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if !lookupCalled {
		t.Fatal("expected GetTicketIDByCommentID to be called")
	}

	if len(queries.addLinkCalls) != 1 {
		t.Fatalf("expected 1 AddGoalActivityLink call, got %d", len(queries.addLinkCalls))
	}
	call := queries.addLinkCalls[0]
	if call.SourceType != "zendesk_ticket" {
		t.Fatalf("stored source_type = %q, want zendesk_ticket", call.SourceType)
	}
	if uuidToString(call.SourceRecordID) != uuidToString(ticketID) {
		t.Fatalf("stored source_record_id = %s, want %s", uuidToString(call.SourceRecordID), uuidToString(ticketID))
	}

	out := res.Data.(*AttributeGoalActivityOutput)
	if out.SourceType != "zendesk_ticket" {
		t.Fatalf("output source_type = %q, want zendesk_ticket", out.SourceType)
	}
	if out.SourceRecordID != uuidToString(ticketID) {
		t.Fatalf("output source_record_id = %s, want %s", out.SourceRecordID, uuidToString(ticketID))
	}
}

func TestAttributeGoalActivityHandler_AttributesGithubIssue(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	goalID := mustUUID(t, "00000000-0000-0000-0000-000000000010")
	issueID := mustUUID(t, "00000000-0000-0000-0000-0000000000f0")

	queries := &mockGoalQuerier{
		summariesFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{ID: goalID, CompanyID: arg.CompanyID, Title: "Ship custom labels", Status: "on_track"},
			}, nil
		},
		clearBySourceFn: func(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error {
			if arg.SourceType != "github_issue" {
				t.Fatalf("clear source_type = %q, want github_issue", arg.SourceType)
			}
			return nil
		},
		addLinkFn: func(ctx context.Context, arg db.AddGoalActivityLinkParams) error {
			if arg.SourceType != "github_issue" {
				t.Fatalf("stored source_type = %q, want github_issue", arg.SourceType)
			}
			if uuidToString(arg.SourceRecordID) != uuidToString(issueID) {
				t.Fatalf("stored source_record_id = %s, want %s", uuidToString(arg.SourceRecordID), uuidToString(issueID))
			}
			return nil
		},
	}

	h := NewAttributeGoalActivityHandler(queries, nil)
	issueSourceID := uuidToString(issueID)
	res, err := h.Execute(context.Background(), &AttributeGoalActivityInput{
		CompanyID:      uuidToString(companyID),
		SourceType:     "github_issue",
		SourceRecordID: &issueSourceID,
		GoalAttributions: []GoalAttributionItem{
			{GoalID: uuidToString(goalID)},
		},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Error)
	}

	out := res.Data.(*AttributeGoalActivityOutput)
	if out.SourceType != "github_issue" {
		t.Fatalf("output source_type = %q, want github_issue", out.SourceType)
	}
}

func TestAttributeGoalActivityHandler_RejectsUnknownZendeskComment(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	goalID := mustUUID(t, "00000000-0000-0000-0000-000000000010")
	commentID := mustUUID(t, "00000000-0000-0000-0000-0000000000c0")

	queries := &mockGoalQuerier{
		summariesFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			t.Fatal("summaries should not be called when comment lookup fails")
			return nil, nil
		},
		getTicketByCommentFn: func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
			return pgtype.UUID{}, pgx.ErrNoRows
		},
	}

	h := NewAttributeGoalActivityHandler(queries, nil)

	commentSourceID := uuidToString(commentID)
	res, err := h.Execute(context.Background(), &AttributeGoalActivityInput{
		CompanyID:      uuidToString(companyID),
		SourceType:     "zendesk_comment",
		SourceRecordID: &commentSourceID,
		GoalAttributions: []GoalAttributionItem{
			{GoalID: uuidToString(goalID)},
		},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected error result for unknown zendesk comment")
	}
}

func TestListGoalsHandler_FiltersCompleted(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	goalActive := mustUUID(t, "00000000-0000-0000-0000-00000000000a")
	goalDone := mustUUID(t, "00000000-0000-0000-0000-00000000000b")

	rows := []db.ListCompanyGoalsRow{
		{ID: goalActive, CompanyID: companyID, Title: "Active goal", Status: "on_track", Priority: "medium"},
		{ID: goalDone, CompanyID: companyID, Title: "Done goal", Status: "complete", Priority: "high"},
	}

	queries := &mockGoalQuerier{
		listFn: func(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
			return rows, nil
		},
	}

	h := NewListGoalsHandler(queries, nil)

	t.Run("excludes completed by default", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &ListGoalsInput{CompanyID: uuidToString(companyID)})
		out := res.Data.(*ListGoalsOutput)
		if out.TotalCount != 1 {
			t.Fatalf("count: got %d want 1", out.TotalCount)
		}
		if out.Goals[0].Status != "on_track" {
			t.Fatalf("wrong goal: %s", out.Goals[0].Status)
		}
	})

	t.Run("includes completed when requested", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &ListGoalsInput{CompanyID: uuidToString(companyID), IncludeCompleted: true})
		out := res.Data.(*ListGoalsOutput)
		if out.TotalCount != 2 {
			t.Fatalf("count: got %d want 2", out.TotalCount)
		}
	})
}
