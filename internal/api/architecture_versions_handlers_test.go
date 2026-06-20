package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// ---------------------------------------------------------------------------
// Mock querier — only the methods the version handlers call.
// ---------------------------------------------------------------------------

type mockArchVersionsQuerier struct {
	db.Querier
	GetArchitectureDocIDByCompanyFn  func(ctx context.Context, companyID pgtype.UUID) (pgtype.UUID, error)
	ListArchitectureDocVersionsFn    func(ctx context.Context, docID pgtype.UUID) ([]db.ListArchitectureDocVersionsRow, error)
	GetArchitectureDocVersionFn      func(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error)
	UpsertArchitectureDocFn          func(ctx context.Context, arg db.UpsertArchitectureDocParams) (db.ArchitectureDoc, error)
	DeleteArchitectureDocChunksFn    func(ctx context.Context, companyID pgtype.UUID) error
	UpsertInteractionChunkFn         func(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error)
	LockArchitectureDocForSnapshotFn func(ctx context.Context, id pgtype.UUID) error
	CreateArchitectureDocVersionFn   func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error)
	GetUserByEmailFn                 func(ctx context.Context, email string) (db.User, error)
}

func (m *mockArchVersionsQuerier) GetArchitectureDocIDByCompany(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetArchitectureDocIDByCompanyFn != nil {
		return m.GetArchitectureDocIDByCompanyFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

func (m *mockArchVersionsQuerier) ListArchitectureDocVersions(ctx context.Context, docID pgtype.UUID) ([]db.ListArchitectureDocVersionsRow, error) {
	if m.ListArchitectureDocVersionsFn != nil {
		return m.ListArchitectureDocVersionsFn(ctx, docID)
	}
	return nil, nil
}

func (m *mockArchVersionsQuerier) GetArchitectureDocVersion(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error) {
	if m.GetArchitectureDocVersionFn != nil {
		return m.GetArchitectureDocVersionFn(ctx, arg)
	}
	return db.GetArchitectureDocVersionRow{}, nil
}

func (m *mockArchVersionsQuerier) UpsertArchitectureDoc(ctx context.Context, arg db.UpsertArchitectureDocParams) (db.ArchitectureDoc, error) {
	if m.UpsertArchitectureDocFn != nil {
		return m.UpsertArchitectureDocFn(ctx, arg)
	}
	return db.ArchitectureDoc{}, nil
}

func (m *mockArchVersionsQuerier) DeleteArchitectureDocChunks(ctx context.Context, companyID pgtype.UUID) error {
	if m.DeleteArchitectureDocChunksFn != nil {
		return m.DeleteArchitectureDocChunksFn(ctx, companyID)
	}
	return nil
}

func (m *mockArchVersionsQuerier) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	if m.UpsertInteractionChunkFn != nil {
		return m.UpsertInteractionChunkFn(ctx, arg)
	}
	return db.UpsertInteractionChunkRow{}, nil
}

func (m *mockArchVersionsQuerier) LockArchitectureDocForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.LockArchitectureDocForSnapshotFn != nil {
		return m.LockArchitectureDocForSnapshotFn(ctx, id)
	}
	return nil
}

func (m *mockArchVersionsQuerier) CreateArchitectureDocVersion(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
	if m.CreateArchitectureDocVersionFn != nil {
		return m.CreateArchitectureDocVersionFn(ctx, arg)
	}
	return db.ArchitectureDocVersion{}, nil
}

func (m *mockArchVersionsQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func archVerTestUUID(b byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

func archVerTestTimestamp() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2025, 3, 4, 12, 0, 0, 0, time.UTC), Valid: true}
}

func archVerAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "test@solo.io", Role: "user"}))
}

func newArchVerTestServer(mock *mockArchVersionsQuerier) *Server {
	return NewServer(
		nil,
		slog.Default(),
		WithQueries(mock),
		WithTxBeginner(&mockTxBeginner{}),
		WithQueriesFactory(func(tx pgx.Tx) db.Querier { return mock }),
	)
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestListArchitectureDocVersions_Success(t *testing.T) {
	companyID := archVerTestUUID(1)
	docID := archVerTestUUID(2)
	userID := archVerTestUUID(50)
	ts := archVerTestTimestamp()

	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			if cID != companyID {
				t.Errorf("expected companyID=%v, got %v", companyID, cID)
			}
			return docID, nil
		},
		ListArchitectureDocVersionsFn: func(ctx context.Context, dID pgtype.UUID) ([]db.ListArchitectureDocVersionsRow, error) {
			if dID != docID {
				t.Errorf("expected docID=%v, got %v", docID, dID)
			}
			return []db.ListArchitectureDocVersionsRow{
				{
					ID:                archVerTestUUID(100),
					ArchitectureDocID: docID,
					VersionNumber:     3,
					Description:       pgtype.Text{String: "third revision", Valid: true},
					CreatedAt:         ts,
					CreatedByUserID:   userID,
					CreatedByName:     pgtype.Text{String: "Alice", Valid: true},
				},
				{
					ID:                archVerTestUUID(101),
					ArchitectureDocID: docID,
					VersionNumber:     2,
					CreatedAt:         ts,
					CreatedByUserID:   userID,
					CreatedByName:     pgtype.Text{String: "Alice", Valid: true},
				},
				{
					ID:                archVerTestUUID(102),
					ArchitectureDocID: docID,
					VersionNumber:     1,
					Description:       pgtype.Text{String: "initial", Valid: true},
					CreatedAt:         ts,
				},
			}, nil
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/architecture-doc/versions", nil)
	req.SetPathValue("id", companyIDStr)
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListArchitectureDocVersions(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []ArchitectureDocVersionSummary
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 summaries, got %d", len(result))
	}

	// Descending order is preserved from sqlc.
	if result[0].VersionNumber != 3 {
		t.Errorf("expected first summary version=3, got %d", result[0].VersionNumber)
	}
	if result[1].VersionNumber != 2 {
		t.Errorf("expected second summary version=2, got %d", result[1].VersionNumber)
	}
	if result[2].VersionNumber != 1 {
		t.Errorf("expected third summary version=1, got %d", result[2].VersionNumber)
	}

	if result[0].Description != "third revision" {
		t.Errorf("expected description='third revision', got %q", result[0].Description)
	}
	if result[0].CreatedBy == nil || result[0].CreatedBy.Name != "Alice" {
		t.Errorf("expected createdBy.Name='Alice', got %+v", result[0].CreatedBy)
	}

	// Version 2 has no description — should be omitted from JSON.
	if result[1].Description != "" {
		t.Errorf("expected empty description on v2, got %q", result[1].Description)
	}

	// Version 1 has no creator — createdBy should be nil.
	if result[2].CreatedBy != nil {
		t.Errorf("expected nil createdBy on v1, got %+v", result[2].CreatedBy)
	}

	if result[0].CreatedAt != ts.Time.Format(time.RFC3339) {
		t.Errorf("unexpected createdAt format: %q", result[0].CreatedAt)
	}
}

func TestListArchitectureDocVersions_DocNotFound(t *testing.T) {
	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			return pgtype.UUID{}, pgx.ErrNoRows
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/architecture-doc/versions", nil)
	req.SetPathValue("id", companyIDStr)
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListArchitectureDocVersions(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestListArchitectureDocVersions_InvalidCompanyID(t *testing.T) {
	server := newArchVerTestServer(&mockArchVersionsQuerier{})

	req := httptest.NewRequest(http.MethodGet, "/api/companies/bad-uuid/architecture-doc/versions", nil)
	req.SetPathValue("id", "bad-uuid")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListArchitectureDocVersions(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetArchitectureDocVersion_Success(t *testing.T) {
	companyID := archVerTestUUID(1)
	docID := archVerTestUUID(2)
	userID := archVerTestUUID(50)
	ts := archVerTestTimestamp()

	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			return docID, nil
		},
		GetArchitectureDocVersionFn: func(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error) {
			if arg.ArchitectureDocID != docID {
				t.Errorf("expected docID=%v, got %v", docID, arg.ArchitectureDocID)
			}
			if arg.VersionNumber != 2 {
				t.Errorf("expected versionNumber=2, got %d", arg.VersionNumber)
			}
			return db.GetArchitectureDocVersionRow{
				ID:                archVerTestUUID(100),
				ArchitectureDocID: docID,
				VersionNumber:     2,
				Content:           "# Architecture v2\n\nFull markdown body.",
				Description:       pgtype.Text{String: "second revision", Valid: true},
				CreatedAt:         ts,
				CreatedByUserID:   userID,
				CreatedByName:     pgtype.Text{String: "Bob", Valid: true},
			}, nil
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/architecture-doc/versions/2", nil)
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("v", "2")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetArchitectureDocVersion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result ArchitectureDocVersionDetail
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}

	if result.VersionNumber != 2 {
		t.Errorf("expected versionNumber=2, got %d", result.VersionNumber)
	}
	if result.Content != "# Architecture v2\n\nFull markdown body." {
		t.Errorf("unexpected content: %q", result.Content)
	}
	if result.Description != "second revision" {
		t.Errorf("expected description='second revision', got %q", result.Description)
	}
	if result.CreatedBy == nil || result.CreatedBy.Name != "Bob" {
		t.Errorf("expected createdBy.Name='Bob', got %+v", result.CreatedBy)
	}
	if result.CreatedAt != ts.Time.Format(time.RFC3339) {
		t.Errorf("unexpected createdAt: %q", result.CreatedAt)
	}
	_ = companyID
}

func TestGetArchitectureDocVersion_NotFound(t *testing.T) {
	docID := archVerTestUUID(2)

	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			return docID, nil
		},
		GetArchitectureDocVersionFn: func(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error) {
			return db.GetArchitectureDocVersionRow{}, pgx.ErrNoRows
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/architecture-doc/versions/99", nil)
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("v", "99")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetArchitectureDocVersion(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestGetArchitectureDocVersion_InvalidVersion(t *testing.T) {
	server := newArchVerTestServer(&mockArchVersionsQuerier{})

	tests := []struct {
		name    string
		version string
	}{
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"negative", "-1"},
		{"empty", ""},
	}

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/architecture-doc/versions/"+tt.version, nil)
			req.SetPathValue("id", companyIDStr)
			req.SetPathValue("v", tt.version)
			req = archVerAuthContext(req)
			w := httptest.NewRecorder()

			server.handleGetArchitectureDocVersion(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

func TestGetArchitectureDocVersion_InvalidCompanyID(t *testing.T) {
	server := newArchVerTestServer(&mockArchVersionsQuerier{})

	req := httptest.NewRequest(http.MethodGet, "/api/companies/bad-uuid/architecture-doc/versions/1", nil)
	req.SetPathValue("id", "bad-uuid")
	req.SetPathValue("v", "1")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetArchitectureDocVersion(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Revert tests
// ---------------------------------------------------------------------------

func TestRevertArchitectureDocVersion_Success(t *testing.T) {
	companyID := archVerTestUUID(1)
	docID := archVerTestUUID(2)
	userID := archVerTestUUID(50)
	ts := archVerTestTimestamp()

	const targetContent = "# Architecture v3\n\nThe content we want to restore."
	const targetVersion int32 = 3

	var (
		gotUpsertContent     string
		gotUpsertUser        pgtype.UUID
		gotSnapshotDocID     pgtype.UUID
		gotSnapshotContent   string
		gotSnapshotDesc      pgtype.Text
		deleteChunksCalled   int
		upsertChunkCallCount int
		lockCalled           int
		fetchedFullVersion   int32
	)

	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			if cID != companyID {
				t.Errorf("expected companyID=%v, got %v", companyID, cID)
			}
			return docID, nil
		},
		GetArchitectureDocVersionFn: func(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error) {
			// First call: load the target version. Subsequent call: re-fetch
			// the just-created version to enrich the response.
			if arg.VersionNumber == targetVersion {
				return db.GetArchitectureDocVersionRow{
					ID:                archVerTestUUID(100),
					ArchitectureDocID: docID,
					VersionNumber:     targetVersion,
					Content:           targetContent,
					Description:       pgtype.Text{String: "third revision", Valid: true},
					CreatedAt:         ts,
					CreatedByUserID:   userID,
					CreatedByName:     pgtype.Text{String: "Alice", Valid: true},
				}, nil
			}
			fetchedFullVersion = arg.VersionNumber
			return db.GetArchitectureDocVersionRow{
				ID:                archVerTestUUID(120),
				ArchitectureDocID: docID,
				VersionNumber:     arg.VersionNumber,
				Content:           targetContent,
				Description:       pgtype.Text{String: "Reverted to v3", Valid: true},
				CreatedAt:         ts,
				CreatedByUserID:   userID,
				CreatedByName:     pgtype.Text{String: "Reverter", Valid: true},
			}, nil
		},
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID}, nil
		},
		UpsertArchitectureDocFn: func(ctx context.Context, arg db.UpsertArchitectureDocParams) (db.ArchitectureDoc, error) {
			gotUpsertContent = arg.Content
			gotUpsertUser = arg.UpdatedByUserID
			if arg.CompanyID != companyID {
				t.Errorf("upsert: expected companyID=%v, got %v", companyID, arg.CompanyID)
			}
			return db.ArchitectureDoc{
				ID:              docID,
				CompanyID:       companyID,
				Content:         arg.Content,
				UpdatedAt:       ts,
				UpdatedByUserID: arg.UpdatedByUserID,
			}, nil
		},
		LockArchitectureDocForSnapshotFn: func(ctx context.Context, id pgtype.UUID) error {
			lockCalled++
			if id != docID {
				t.Errorf("lock: expected docID=%v, got %v", docID, id)
			}
			return nil
		},
		CreateArchitectureDocVersionFn: func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
			gotSnapshotDocID = arg.ArchitectureDocID
			gotSnapshotContent = arg.Content
			gotSnapshotDesc = arg.Description
			return db.ArchitectureDocVersion{
				ID:                archVerTestUUID(101),
				ArchitectureDocID: arg.ArchitectureDocID,
				VersionNumber:     7,
				Content:           arg.Content,
				Description:       arg.Description,
				CreatedAt:         ts,
				CreatedByUserID:   arg.CreatedByUserID,
			}, nil
		},
		DeleteArchitectureDocChunksFn: func(ctx context.Context, cID pgtype.UUID) error {
			deleteChunksCalled++
			if cID != companyID {
				t.Errorf("delete chunks: expected companyID=%v, got %v", companyID, cID)
			}
			return nil
		},
		UpsertInteractionChunkFn: func(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
			upsertChunkCallCount++
			if arg.CompanyID != companyID {
				t.Errorf("chunk: expected companyID=%v, got %v", companyID, arg.CompanyID)
			}
			if arg.SourceType != "architecture_doc" {
				t.Errorf("chunk: expected sourceType=architecture_doc, got %q", arg.SourceType)
			}
			return db.UpsertInteractionChunkRow{}, nil
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/architecture-doc/versions/3/revert", nil)
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("v", "3")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertArchitectureDocVersion(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	// Live doc must be upserted with the target version's content.
	if gotUpsertContent != targetContent {
		t.Errorf("upsert content mismatch: want %q, got %q", targetContent, gotUpsertContent)
	}
	if gotUpsertUser != userID {
		t.Errorf("upsert user mismatch: want %v, got %v", userID, gotUpsertUser)
	}

	// Snapshot must be against the same doc ID with the target content and
	// the revert-marker description.
	if gotSnapshotDocID != docID {
		t.Errorf("snapshot doc id mismatch: want %v, got %v", docID, gotSnapshotDocID)
	}
	if gotSnapshotContent != targetContent {
		t.Errorf("snapshot content mismatch: want %q, got %q", targetContent, gotSnapshotContent)
	}
	if !gotSnapshotDesc.Valid || gotSnapshotDesc.String != "Reverted to v3" {
		t.Errorf("snapshot description mismatch: want %q, got %+v", "Reverted to v3", gotSnapshotDesc)
	}
	if lockCalled != 1 {
		t.Errorf("expected lock to be called once, got %d", lockCalled)
	}

	// Chunks must be deleted and rebuilt.
	if deleteChunksCalled != 1 {
		t.Errorf("expected DeleteArchitectureDocChunks to be called once, got %d", deleteChunksCalled)
	}
	if upsertChunkCallCount < 1 {
		t.Errorf("expected at least one chunk upsert, got %d", upsertChunkCallCount)
	}

	// Response should reflect the new version (7) with description and creator.
	var result ArchitectureDocVersionSummary
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if result.VersionNumber != 7 {
		t.Errorf("expected new versionNumber=7, got %d", result.VersionNumber)
	}
	if result.Description != "Reverted to v3" {
		t.Errorf("expected description=%q, got %q", "Reverted to v3", result.Description)
	}
	if result.CreatedAt != ts.Time.Format(time.RFC3339) {
		t.Errorf("unexpected createdAt: %q", result.CreatedAt)
	}
	if result.CreatedBy == nil || result.CreatedBy.Name != "Reverter" {
		t.Errorf("expected createdBy.Name=Reverter, got %+v", result.CreatedBy)
	}
	if fetchedFullVersion != 7 {
		t.Errorf("expected re-fetch of new version 7, got %d", fetchedFullVersion)
	}
}

func TestRevertArchitectureDocVersion_DocNotFound(t *testing.T) {
	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			return pgtype.UUID{}, pgx.ErrNoRows
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/architecture-doc/versions/1/revert", nil)
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("v", "1")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertArchitectureDocVersion(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestRevertArchitectureDocVersion_VersionNotFound(t *testing.T) {
	docID := archVerTestUUID(2)

	mock := &mockArchVersionsQuerier{
		GetArchitectureDocIDByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (pgtype.UUID, error) {
			return docID, nil
		},
		GetArchitectureDocVersionFn: func(ctx context.Context, arg db.GetArchitectureDocVersionParams) (db.GetArchitectureDocVersionRow, error) {
			return db.GetArchitectureDocVersionRow{}, pgx.ErrNoRows
		},
	}

	server := newArchVerTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/architecture-doc/versions/99/revert", nil)
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("v", "99")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertArchitectureDocVersion(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestRevertArchitectureDocVersion_InvalidVersion(t *testing.T) {
	server := newArchVerTestServer(&mockArchVersionsQuerier{})

	tests := []struct {
		name    string
		version string
	}{
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"negative", "-1"},
		{"empty", ""},
	}

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/architecture-doc/versions/"+tt.version+"/revert", nil)
			req.SetPathValue("id", companyIDStr)
			req.SetPathValue("v", tt.version)
			req = archVerAuthContext(req)
			w := httptest.NewRecorder()

			server.handleRevertArchitectureDocVersion(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

func TestRevertArchitectureDocVersion_InvalidCompanyID(t *testing.T) {
	server := newArchVerTestServer(&mockArchVersionsQuerier{})

	req := httptest.NewRequest(http.MethodPost, "/api/companies/bad-uuid/architecture-doc/versions/1/revert", nil)
	req.SetPathValue("id", "bad-uuid")
	req.SetPathValue("v", "1")
	req = archVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertArchitectureDocVersion(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}
