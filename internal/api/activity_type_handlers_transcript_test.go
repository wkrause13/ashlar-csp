package api

import (
	"bytes"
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

type transcriptActivityTypeMockQuerier struct {
	db.Querier

	CreateActivityTypeFunc func(ctx context.Context, arg db.CreateActivityTypeParams) (db.ActivityType, error)
	ListActivityTypesFunc  func(ctx context.Context) ([]db.ActivityType, error)
	GetActivityTypeFunc    func(ctx context.Context, id pgtype.UUID) (db.ActivityType, error)
	UpdateActivityTypeFunc func(ctx context.Context, arg db.UpdateActivityTypeParams) (db.ActivityType, error)
	DeleteActivityTypeFunc func(ctx context.Context, id pgtype.UUID) error
}

func (m *transcriptActivityTypeMockQuerier) CreateActivityType(ctx context.Context, arg db.CreateActivityTypeParams) (db.ActivityType, error) {
	return m.CreateActivityTypeFunc(ctx, arg)
}

func (m *transcriptActivityTypeMockQuerier) ListActivityTypes(ctx context.Context) ([]db.ActivityType, error) {
	return m.ListActivityTypesFunc(ctx)
}

func (m *transcriptActivityTypeMockQuerier) GetActivityType(ctx context.Context, id pgtype.UUID) (db.ActivityType, error) {
	return m.GetActivityTypeFunc(ctx, id)
}

func (m *transcriptActivityTypeMockQuerier) UpdateActivityType(ctx context.Context, arg db.UpdateActivityTypeParams) (db.ActivityType, error) {
	return m.UpdateActivityTypeFunc(ctx, arg)
}

func (m *transcriptActivityTypeMockQuerier) DeleteActivityType(ctx context.Context, id pgtype.UUID) error {
	return m.DeleteActivityTypeFunc(ctx, id)
}

func TestListActivityTypes_IncludesSystemType(t *testing.T) {
	mock := &transcriptActivityTypeMockQuerier{
		ListActivityTypesFunc: func(ctx context.Context) ([]db.ActivityType, error) {
			return []db.ActivityType{
				{
					ID:             pgtype.UUID{Valid: true},
					Name:           "Transcript",
					Description:    pgtype.Text{String: "System transcript", Valid: true},
					DefaultContent: pgtype.Text{},
					CustomFields:   []byte("[]"),
					IsActive:       pgtype.Bool{Bool: true, Valid: true},
					CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
					UpdatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
					Icon:           pgtype.Text{String: "file-text", Valid: true},
					Color:          pgtype.Text{String: "gray", Valid: true},
					SystemType:     pgtype.Text{String: "transcript", Valid: true},
				},
			}, nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/activity-types", nil)
	rr := httptest.NewRecorder()

	s.handleListActivityTypes(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload []struct {
		Name       string `json:"name"`
		SystemType string `json:"systemType"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to unmarshal response: %v (body=%s)", err, rr.Body.String())
	}
	if len(payload) != 1 {
		t.Fatalf("len(payload)=%d want 1", len(payload))
	}
	if payload[0].SystemType != "transcript" {
		t.Fatalf("systemType=%q want transcript", payload[0].SystemType)
	}
}

func TestUpdateActivityType_RejectsSystemBackedTypes(t *testing.T) {
	typeID := "00000000-0000-0000-0000-000000000012"
	typeUUID, _ := parseUUID(typeID)

	calledUpdate := false
	mock := &transcriptActivityTypeMockQuerier{
		GetActivityTypeFunc: func(ctx context.Context, id pgtype.UUID) (db.ActivityType, error) {
			return db.ActivityType{
				ID:         typeUUID,
				Name:       "Transcript",
				IsActive:   pgtype.Bool{Bool: true, Valid: true},
				SystemType: pgtype.Text{String: "transcript", Valid: true},
			}, nil
		},
		UpdateActivityTypeFunc: func(ctx context.Context, arg db.UpdateActivityTypeParams) (db.ActivityType, error) {
			calledUpdate = true
			return db.ActivityType{}, nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body, _ := json.Marshal(UpdateActivityTypeRequest{Name: "Transcript", Icon: "file-text", Color: "gray"})
	req := httptest.NewRequest(http.MethodPut, "/api/activity-types/"+typeID, bytes.NewBuffer(body))
	req.SetPathValue("id", typeID)
	rr := httptest.NewRecorder()

	s.handleUpdateActivityType(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if calledUpdate {
		t.Fatalf("UpdateActivityType should not be called for system-backed activity types")
	}
}

func TestDeleteActivityType_RejectsSystemBackedTypes(t *testing.T) {
	typeID := "00000000-0000-0000-0000-000000000013"
	typeUUID, _ := parseUUID(typeID)

	calledDelete := false
	mock := &transcriptActivityTypeMockQuerier{
		GetActivityTypeFunc: func(ctx context.Context, id pgtype.UUID) (db.ActivityType, error) {
			return db.ActivityType{
				ID:         typeUUID,
				Name:       "Transcript",
				IsActive:   pgtype.Bool{Bool: true, Valid: true},
				SystemType: pgtype.Text{String: "transcript", Valid: true},
			}, nil
		},
		DeleteActivityTypeFunc: func(ctx context.Context, id pgtype.UUID) error {
			calledDelete = true
			return nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodDelete, "/api/activity-types/"+typeID, nil)
	req.SetPathValue("id", typeID)
	rr := httptest.NewRecorder()

	s.handleDeleteActivityType(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if calledDelete {
		t.Fatalf("DeleteActivityType should not be called for system-backed activity types")
	}
}

func TestCreateActivityType_RejectsReservedTranscriptName(t *testing.T) {
	calledCreate := false
	mock := &transcriptActivityTypeMockQuerier{
		UpdateActivityTypeFunc: func(ctx context.Context, arg db.UpdateActivityTypeParams) (db.ActivityType, error) {
			t.Fatal("UpdateActivityType should not be called")
			return db.ActivityType{}, nil
		},
		DeleteActivityTypeFunc: func(ctx context.Context, id pgtype.UUID) error {
			t.Fatal("DeleteActivityType should not be called")
			return nil
		},
		ListActivityTypesFunc: func(ctx context.Context) ([]db.ActivityType, error) {
			return nil, nil
		},
	}
	mock.CreateActivityTypeFunc = func(ctx context.Context, arg db.CreateActivityTypeParams) (db.ActivityType, error) {
		calledCreate = true
		return db.ActivityType{}, nil
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body, _ := json.Marshal(CreateActivityTypeRequest{Name: "Transcript"})
	req := httptest.NewRequest(http.MethodPost, "/api/activity-types", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	s.handleCreateActivityType(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if calledCreate {
		t.Fatalf("CreateActivityType should not be called for reserved name")
	}
}

func TestUpdateActivityType_RejectsReservedTranscriptName(t *testing.T) {
	typeID := "00000000-0000-0000-0000-000000000014"
	typeUUID, _ := parseUUID(typeID)

	calledUpdate := false
	mock := &transcriptActivityTypeMockQuerier{
		GetActivityTypeFunc: func(ctx context.Context, id pgtype.UUID) (db.ActivityType, error) {
			return db.ActivityType{
				ID:       typeUUID,
				Name:     "Custom",
				IsActive: pgtype.Bool{Bool: true, Valid: true},
			}, nil
		},
		UpdateActivityTypeFunc: func(ctx context.Context, arg db.UpdateActivityTypeParams) (db.ActivityType, error) {
			calledUpdate = true
			return db.ActivityType{}, nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body, _ := json.Marshal(UpdateActivityTypeRequest{Name: "Transcript", Icon: "file-text", Color: "gray"})
	req := httptest.NewRequest(http.MethodPut, "/api/activity-types/"+typeID, bytes.NewBuffer(body))
	req.SetPathValue("id", typeID)
	rr := httptest.NewRecorder()

	s.handleUpdateActivityType(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if calledUpdate {
		t.Fatalf("UpdateActivityType should not be called for reserved name")
	}
}
