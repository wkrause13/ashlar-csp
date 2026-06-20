package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type transcriptActivityLogMockQuerier struct {
	db.Querier

	CreateActivityLogFunc func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error)
	UpdateActivityLogFunc func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error)

	ClearInternalAttendeesFunc func(ctx context.Context, id pgtype.UUID) error
	ClearExternalAttendeesFunc func(ctx context.Context, id pgtype.UUID) error
	GetInternalAttendeesFunc   func(ctx context.Context, id pgtype.UUID) ([]db.User, error)
	GetExternalAttendeesFunc   func(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error)

	UpsertActivityLogTranscriptFunc func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error)
}

func (m *transcriptActivityLogMockQuerier) CreateActivityLog(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
	return m.CreateActivityLogFunc(ctx, arg)
}

func (m *transcriptActivityLogMockQuerier) UpdateActivityLog(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
	return m.UpdateActivityLogFunc(ctx, arg)
}

func (m *transcriptActivityLogMockQuerier) ClearInternalAttendees(ctx context.Context, id pgtype.UUID) error {
	if m.ClearInternalAttendeesFunc == nil {
		return nil
	}
	return m.ClearInternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogMockQuerier) ClearExternalAttendees(ctx context.Context, id pgtype.UUID) error {
	if m.ClearExternalAttendeesFunc == nil {
		return nil
	}
	return m.ClearExternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogMockQuerier) GetInternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.User, error) {
	if m.GetInternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetInternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogMockQuerier) GetExternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error) {
	if m.GetExternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetExternalAttendeesFunc(ctx, id)
}

func (m *transcriptActivityLogMockQuerier) UpsertActivityLogTranscript(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
	return m.UpsertActivityLogTranscriptFunc(ctx, arg)
}

type transcriptWriteState struct {
	created        bool
	updated        bool
	artifact       bool
	committed      bool
	rolledBack     bool
	createParams   db.CreateActivityLogParams
	updateParams   db.UpdateActivityLogParams
	artifactParams db.UpsertActivityLogTranscriptParams
	createRow      db.CreateActivityLogRow
	updateRow      db.UpdateActivityLogRow
	failArtifact   bool
}

type transcriptWriteTxMock struct {
	state *transcriptWriteState
}

func (t *transcriptWriteTxMock) Commit(ctx context.Context) error {
	t.state.committed = true
	return nil
}

func (t *transcriptWriteTxMock) Rollback(ctx context.Context) error {
	t.state.rolledBack = true
	t.state.created = false
	t.state.updated = false
	t.state.artifact = false
	return nil
}

func TestCreateTranscriptActivityLog_CommitsPendingArtifact(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000021")
	typeID := mustUUID(t, "00000000-0000-0000-0000-000000000022")
	logID := mustUUID(t, "00000000-0000-0000-0000-000000000023")

	state := &transcriptWriteState{}
	mock := &transcriptActivityLogMockQuerier{
		CreateActivityLogFunc: func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
			state.created = true
			state.createParams = arg
			state.createRow = db.CreateActivityLogRow{
				ID:                logID,
				CompanyID:         companyID,
				ActivityTypeID:    typeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      arg.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}
			return state.createRow, nil
		},
		UpsertActivityLogTranscriptFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			state.artifact = true
			state.artifactParams = arg
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				CreatedAt:        pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:        pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}, nil
		},
	}
	tx := &transcriptWriteTxMock{state: state}
	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := CreateActivityLogRequest{
		ActivityTypeID: "00000000-0000-0000-0000-000000000022",
		Subject:        "Transcript call",
		Content:        "Alice: hello\nBob: hi",
	}

	log, _, err := s.createTranscriptActivityLog(
		context.Background(),
		mock,
		tx,
		req,
		companyID,
		typeID,
		stampSystemType(json.RawMessage(`{"existing":"keep"}`), transcriptSystemType),
		pgtype.Timestamptz{Time: time.Now(), Valid: true},
		pgtype.UUID{},
		nil,
	)
	if err != nil {
		t.Fatalf("createTranscriptActivityLog() error = %v", err)
	}

	if !state.committed {
		t.Fatalf("expected transaction commit")
	}
	if state.rolledBack {
		t.Fatalf("did not expect rollback")
	}
	if log.ID != logID {
		t.Fatalf("log.ID=%v want %v", log.ID, logID)
	}
	if !state.created {
		t.Fatalf("expected activity log to be created")
	}
	if !state.artifact {
		t.Fatalf("expected transcript artifact to be created")
	}
	if got := string(state.createParams.CustomFieldValues); !jsonHasSystemType(got, "transcript") {
		t.Fatalf("custom field values missing transcript system type: %s", got)
	}
	if got := string(state.artifactParams.CallOutline); got != `[]` {
		t.Fatalf("call_outline=%s want []", got)
	}
	if state.artifactParams.ProcessingStatus != "pending" {
		t.Fatalf("processing_status=%q want pending", state.artifactParams.ProcessingStatus)
	}
}

func TestCreateTranscriptActivityLog_RollsBackOnArtifactFailure(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000041")
	typeID := mustUUID(t, "00000000-0000-0000-0000-000000000042")
	logID := mustUUID(t, "00000000-0000-0000-0000-000000000043")

	state := &transcriptWriteState{failArtifact: true}
	mock := &transcriptActivityLogMockQuerier{
		CreateActivityLogFunc: func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
			state.created = true
			state.createParams = arg
			state.createRow = db.CreateActivityLogRow{
				ID:                logID,
				CompanyID:         companyID,
				ActivityTypeID:    typeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      arg.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}
			return state.createRow, nil
		},
		UpsertActivityLogTranscriptFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			state.artifact = true
			state.artifactParams = arg
			return db.ActivityLogTranscript{}, assertError("transcript artifact write failed")
		},
	}
	tx := &transcriptWriteTxMock{state: state}
	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	_, _, err := s.createTranscriptActivityLog(
		context.Background(),
		mock,
		tx,
		CreateActivityLogRequest{ActivityTypeID: typeID.String(), Subject: "Transcript call", Content: "Alice: hello"},
		companyID,
		typeID,
		stampSystemType(nil, transcriptSystemType),
		pgtype.Timestamptz{Time: time.Now(), Valid: true},
		pgtype.UUID{},
		nil,
	)
	if err == nil {
		t.Fatal("expected error")
	}
	if !state.rolledBack {
		t.Fatalf("expected rollback")
	}
	if state.committed {
		t.Fatalf("did not expect commit")
	}
	if state.created || state.artifact {
		t.Fatalf("expected rollback to clear staged writes; got created=%v artifact=%v", state.created, state.artifact)
	}
}

func TestUpdateTranscriptActivityLog_CommitsPendingArtifact(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000031")
	logID := mustUUID(t, "00000000-0000-0000-0000-000000000032")
	typeID := mustUUID(t, "00000000-0000-0000-0000-000000000033")

	state := &transcriptWriteState{}
	mock := &transcriptActivityLogMockQuerier{
		UpdateActivityLogFunc: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			state.updated = true
			state.updateParams = arg
			state.updateRow = db.UpdateActivityLogRow{
				ID:                logID,
				CompanyID:         companyID,
				ActivityTypeID:    typeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      arg.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}
			return state.updateRow, nil
		},
		UpsertActivityLogTranscriptFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			state.artifact = true
			state.artifactParams = arg
			return db.ActivityLogTranscript{
				ActivityLogID:    arg.ActivityLogID,
				ProcessingStatus: arg.ProcessingStatus,
				CreatedAt:        pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:        pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}, nil
		},
	}
	tx := &transcriptWriteTxMock{state: state}
	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	log, _, _, err := s.updateTranscriptActivityLog(
		context.Background(),
		mock,
		tx,
		logID,
		companyID,
		UpdateActivityLogRequest{
			Subject:           "Updated transcript call",
			Content:           "Alice: updated\nBob: updated",
			CustomFieldValues: json.RawMessage(`{"system_type":"other","existing":"updated"}`),
		},
		pgtype.Timestamptz{Time: time.Now(), Valid: true},
		stampSystemType(json.RawMessage(`{"system_type":"other","existing":"updated"}`), transcriptSystemType),
		nil,
	)
	if err != nil {
		t.Fatalf("updateTranscriptActivityLog() error = %v", err)
	}

	if !state.committed {
		t.Fatalf("expected transaction commit")
	}
	if state.rolledBack {
		t.Fatalf("did not expect rollback")
	}
	if log.ID != logID {
		t.Fatalf("log.ID=%v want %v", log.ID, logID)
	}
	if !state.updated || !state.artifact {
		t.Fatalf("expected update and artifact write")
	}
	if got := string(state.updateParams.CustomFieldValues); !jsonHasSystemType(got, "transcript") {
		t.Fatalf("custom field values missing transcript system type: %s", got)
	}
	if got := string(state.artifactParams.CallOutline); got != `[]` {
		t.Fatalf("call_outline=%s want []", got)
	}
}

func TestUpdateTranscriptActivityLog_RollsBackOnArtifactFailure(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000051")
	logID := mustUUID(t, "00000000-0000-0000-0000-000000000052")
	typeID := mustUUID(t, "00000000-0000-0000-0000-000000000053")

	state := &transcriptWriteState{failArtifact: true}
	mock := &transcriptActivityLogMockQuerier{
		UpdateActivityLogFunc: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			state.updated = true
			state.updateParams = arg
			state.updateRow = db.UpdateActivityLogRow{
				ID:                logID,
				CompanyID:         companyID,
				ActivityTypeID:    typeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      arg.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}
			return state.updateRow, nil
		},
		UpsertActivityLogTranscriptFunc: func(ctx context.Context, arg db.UpsertActivityLogTranscriptParams) (db.ActivityLogTranscript, error) {
			state.artifact = true
			state.artifactParams = arg
			return db.ActivityLogTranscript{}, assertError("transcript artifact write failed")
		},
	}
	tx := &transcriptWriteTxMock{state: state}
	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	_, _, _, err := s.updateTranscriptActivityLog(
		context.Background(),
		mock,
		tx,
		logID,
		companyID,
		UpdateActivityLogRequest{
			Subject: "Updated transcript call",
			Content: "Alice: updated",
		},
		pgtype.Timestamptz{Time: time.Now(), Valid: true},
		stampSystemType(nil, transcriptSystemType),
		nil,
	)
	if err == nil {
		t.Fatal("expected error")
	}
	if !state.rolledBack {
		t.Fatalf("expected rollback")
	}
	if state.committed {
		t.Fatalf("did not expect commit")
	}
	if state.updated || state.artifact {
		t.Fatalf("expected rollback to clear staged writes; got updated=%v artifact=%v", state.updated, state.artifact)
	}
}

func mustUUID(t *testing.T, id string) pgtype.UUID {
	t.Helper()
	uuid, err := parseUUID(id)
	if err != nil {
		t.Fatalf("parseUUID(%q): %v", id, err)
	}
	return uuid
}

func jsonHasSystemType(raw string, want string) bool {
	var v map[string]any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return false
	}
	return v["system_type"] == want
}

func assertError(msg string) error {
	return &testError{msg: msg}
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}
