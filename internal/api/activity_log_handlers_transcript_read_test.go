package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type transcriptActivityLogReadMockQuerier struct {
	db.Querier

	GetActivityLogByIDFunc                   func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error)
	GetActivityLogTranscriptFunc             func(ctx context.Context, id pgtype.UUID) (db.ActivityLogTranscript, error)
	GetInternalAttendeesFunc                 func(ctx context.Context, id pgtype.UUID) ([]db.User, error)
	GetExternalAttendeesFunc                 func(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error)
	ListTranscriptActivityLogsByCompanyFunc  func(ctx context.Context, params db.ListTranscriptActivityLogsByCompanyParams) ([]db.ListTranscriptActivityLogsByCompanyRow, error)
	CountTranscriptActivityLogsByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (int64, error)
	ListActivityLogsByCompanyFunc            func(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error)
	CountActivityLogsByCompanyFunc           func(ctx context.Context, companyID pgtype.UUID) (int64, error)
	ListActivityLogGoalsByActivityLogIDsFunc func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error)
}

func (m *transcriptActivityLogReadMockQuerier) GetActivityLogByID(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error) {
	return m.GetActivityLogByIDFunc(ctx, id)
}

func (m *transcriptActivityLogReadMockQuerier) GetActivityLogTranscript(ctx context.Context, id pgtype.UUID) (db.ActivityLogTranscript, error) {
	return m.GetActivityLogTranscriptFunc(ctx, id)
}

func (m *transcriptActivityLogReadMockQuerier) GetInternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.User, error) {
	if m.GetInternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetInternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogReadMockQuerier) GetExternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error) {
	if m.GetExternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetExternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogReadMockQuerier) ListTranscriptActivityLogsByCompany(ctx context.Context, params db.ListTranscriptActivityLogsByCompanyParams) ([]db.ListTranscriptActivityLogsByCompanyRow, error) {
	return m.ListTranscriptActivityLogsByCompanyFunc(ctx, params)
}

func (m *transcriptActivityLogReadMockQuerier) CountTranscriptActivityLogsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return m.CountTranscriptActivityLogsByCompanyFunc(ctx, companyID)
}

func (m *transcriptActivityLogReadMockQuerier) ListActivityLogsByCompany(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
	return m.ListActivityLogsByCompanyFunc(ctx, params)
}

func (m *transcriptActivityLogReadMockQuerier) CountActivityLogsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return m.CountActivityLogsByCompanyFunc(ctx, companyID)
}

func (m *transcriptActivityLogReadMockQuerier) ListActivityLogGoalsByActivityLogIDs(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
	if m.ListActivityLogGoalsByActivityLogIDsFunc == nil {
		return nil, nil
	}
	return m.ListActivityLogGoalsByActivityLogIDsFunc(ctx, ids)
}

func TestActivityLogDetail_TranscriptIncludesTranscriptArtifacts(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000501")
	logID := mustUUID(t, "00000000-0000-0000-0000-000000000502")

	mock := &transcriptActivityLogReadMockQuerier{
		GetActivityLogByIDFunc: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error) {
			return db.GetActivityLogByIDRow{
				ID:                     logID,
				CompanyID:              companyID,
				ActivityTypeID:         mustUUID(t, "00000000-0000-0000-0000-000000000503"),
				ActivityTypeName:       test.NewValidText("Transcript"),
				ActivityTypeIcon:       test.NewValidText("message-square"),
				ActivityTypeColor:      test.NewValidText("blue"),
				ActivityTypeSystemType: test.NewValidText("transcript"),
				Subject:                test.NewValidText("Customer call"),
				Content:                test.NewValidText("Alice: hello"),
				ActivityDate:           test.NewValidTimestamptz(time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)),
				CustomFieldValues:      []byte(`{"system_type":"transcript"}`),
				CreatedAt:              test.NewValidTimestamptz(time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)),
				UpdatedAt:              test.NewValidTimestamptz(time.Date(2026, 3, 20, 13, 0, 0, 0, time.UTC)),
			}, nil
		},
		GetActivityLogTranscriptFunc: func(ctx context.Context, id pgtype.UUID) (db.ActivityLogTranscript, error) {
			return db.ActivityLogTranscript{
				ActivityLogID:    logID,
				ProcessingStatus: "completed",
				ParsedTranscript: []byte(`[{"speakerId":"Alice","sentences":[{"text":"hello"}]}]`),
				ShortSummary:     test.NewValidText("Short summary"),
				DetailedSummary:  test.NewValidText("Detailed summary"),
				Highlights:       []byte(`["Key point"]`),
				ActionItems:      []byte(`[{"description":"Follow up","assignee":"Alice"}]`),
				CallOutline:      []byte(`[{"section":"Intro"}]`),
				ProcessedAt:      test.NewValidTimestamptz(time.Date(2026, 3, 20, 13, 30, 0, 0, time.UTC)),
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyID.String()+"/activity-logs/"+logID.String(), nil)
	req.SetPathValue("id", companyID.String())
	req.SetPathValue("logId", logID.String())
	rr := httptest.NewRecorder()

	server.handleGetActivityLog(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload struct {
		SystemType string `json:"systemType"`
		Transcript struct {
			ProcessingState  string           `json:"processingState"`
			ShortSummary     string           `json:"shortSummary"`
			DetailedSummary  string           `json:"detailedSummary"`
			Highlights       []string         `json:"highlights"`
			ActionItems      []map[string]any `json:"actionItems"`
			CallOutline      []map[string]any `json:"callOutline"`
			ParsedTranscript []map[string]any `json:"parsedTranscript"`
		} `json:"transcript"`
		Goals []ActivityGoalResponse `json:"goals"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v body=%s", err, rr.Body.String())
	}

	if payload.SystemType != "transcript" {
		t.Fatalf("systemType=%q want transcript", payload.SystemType)
	}
	if payload.Transcript.ProcessingState != "completed" {
		t.Fatalf("processingState=%q want completed", payload.Transcript.ProcessingState)
	}
	if payload.Transcript.ShortSummary != "Short summary" {
		t.Fatalf("shortSummary=%q want Short summary", payload.Transcript.ShortSummary)
	}
	if payload.Transcript.DetailedSummary != "Detailed summary" {
		t.Fatalf("detailedSummary=%q want Detailed summary", payload.Transcript.DetailedSummary)
	}
	if len(payload.Transcript.Highlights) != 1 || payload.Transcript.Highlights[0] != "Key point" {
		t.Fatalf("highlights=%v want [Key point]", payload.Transcript.Highlights)
	}
	if len(payload.Transcript.ActionItems) != 1 {
		t.Fatalf("actionItems=%v want one item", payload.Transcript.ActionItems)
	}
	if len(payload.Transcript.CallOutline) != 1 {
		t.Fatalf("callOutline=%v want one item", payload.Transcript.CallOutline)
	}
	if len(payload.Transcript.ParsedTranscript) != 1 {
		t.Fatalf("parsedTranscript=%v want one segment", payload.Transcript.ParsedTranscript)
	}
	if len(payload.Goals) != 0 {
		t.Fatalf("goals=%v want empty", payload.Goals)
	}
}

func TestListActivityLogs_SystemTypeTranscript(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000511")
	calledTranscriptList := false

	mock := &transcriptActivityLogReadMockQuerier{
		ListTranscriptActivityLogsByCompanyFunc: func(ctx context.Context, params db.ListTranscriptActivityLogsByCompanyParams) ([]db.ListTranscriptActivityLogsByCompanyRow, error) {
			calledTranscriptList = true
			if params.CompanyID != companyID {
				t.Fatalf("unexpected company id: %v", params.CompanyID)
			}
			return nil, nil
		},
		CountTranscriptActivityLogsByCompanyFunc: func(ctx context.Context, id pgtype.UUID) (int64, error) {
			return 0, nil
		},
		ListActivityLogsByCompanyFunc: func(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
			t.Fatalf("ListActivityLogsByCompany should not be called when systemType=transcript")
			return nil, nil
		},
		CountActivityLogsByCompanyFunc: func(ctx context.Context, companyID pgtype.UUID) (int64, error) {
			t.Fatalf("CountActivityLogsByCompany should not be called when systemType=transcript")
			return 0, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyID.String()+"/activity-logs?systemType=transcript", nil)
	req.SetPathValue("id", companyID.String())
	rr := httptest.NewRecorder()

	server.handleListActivityLogs(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if !calledTranscriptList {
		t.Fatal("expected ListTranscriptActivityLogsByCompany to be called")
	}
}

func TestToActivityLogTranscriptResponse_FailedStateOmitsLastProcessedAt(t *testing.T) {
	resp := toActivityLogTranscriptResponse(db.ActivityLogTranscript{
		ProcessingStatus: "failed",
		LastError:        test.NewValidText("queue failure"),
		ProcessedAt:      test.NewValidTimestamptz(time.Date(2026, 3, 20, 13, 30, 0, 0, time.UTC)),
	})

	if resp.LastProcessedAt != "" {
		t.Fatalf("lastProcessedAt=%q want empty for failed transcript", resp.LastProcessedAt)
	}
	if resp.LastError != "queue failure" {
		t.Fatalf("lastError=%q want queue failure", resp.LastError)
	}
}
