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
	"github.com/solo-io/customer360/internal/versioning"
)

// ---------------------------------------------------------------------------
// Mock querier — only the methods the env-version handlers call.
// ---------------------------------------------------------------------------

type mockEnvVersionsQuerier struct {
	db.Querier
	ListEnvironmentVersionsFn     func(ctx context.Context, envID pgtype.UUID) ([]db.ListEnvironmentVersionsRow, error)
	GetEnvironmentVersionFn       func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error)
	GetUserByEmailFn              func(ctx context.Context, email string) (db.User, error)
	UpdateEnvironmentFn           func(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error)
	DeleteProductsByEnvironmentFn func(ctx context.Context, envID pgtype.UUID) error
	InsertProductSnapshotFn       func(ctx context.Context, arg db.InsertProductSnapshotParams) (db.EnvironmentProduct, error)
	DeleteClustersByEnvironmentFn func(ctx context.Context, envID pgtype.UUID) error
	InsertClusterSnapshotFn       func(ctx context.Context, arg db.InsertClusterSnapshotParams) (db.EnvironmentCluster, error)
	LockEnvironmentForSnapshotFn  func(ctx context.Context, id pgtype.UUID) error
	GetEnvironmentFn              func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	ListProductsByEnvironmentFn   func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironmentFn   func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	CreateEnvironmentVersionFn    func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
}

func (m *mockEnvVersionsQuerier) ListEnvironmentVersions(ctx context.Context, envID pgtype.UUID) ([]db.ListEnvironmentVersionsRow, error) {
	if m.ListEnvironmentVersionsFn != nil {
		return m.ListEnvironmentVersionsFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockEnvVersionsQuerier) GetEnvironmentVersion(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
	if m.GetEnvironmentVersionFn != nil {
		return m.GetEnvironmentVersionFn(ctx, arg)
	}
	return db.GetEnvironmentVersionRow{}, nil
}

func (m *mockEnvVersionsQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, nil
}

func (m *mockEnvVersionsQuerier) UpdateEnvironment(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error) {
	if m.UpdateEnvironmentFn != nil {
		return m.UpdateEnvironmentFn(ctx, arg)
	}
	return db.AccountEnvironment{}, nil
}

func (m *mockEnvVersionsQuerier) DeleteProductsByEnvironment(ctx context.Context, envID pgtype.UUID) error {
	if m.DeleteProductsByEnvironmentFn != nil {
		return m.DeleteProductsByEnvironmentFn(ctx, envID)
	}
	return nil
}

func (m *mockEnvVersionsQuerier) InsertProductSnapshot(ctx context.Context, arg db.InsertProductSnapshotParams) (db.EnvironmentProduct, error) {
	if m.InsertProductSnapshotFn != nil {
		return m.InsertProductSnapshotFn(ctx, arg)
	}
	return db.EnvironmentProduct{}, nil
}

func (m *mockEnvVersionsQuerier) DeleteClustersByEnvironment(ctx context.Context, envID pgtype.UUID) error {
	if m.DeleteClustersByEnvironmentFn != nil {
		return m.DeleteClustersByEnvironmentFn(ctx, envID)
	}
	return nil
}

func (m *mockEnvVersionsQuerier) InsertClusterSnapshot(ctx context.Context, arg db.InsertClusterSnapshotParams) (db.EnvironmentCluster, error) {
	if m.InsertClusterSnapshotFn != nil {
		return m.InsertClusterSnapshotFn(ctx, arg)
	}
	return db.EnvironmentCluster{}, nil
}

func (m *mockEnvVersionsQuerier) LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.LockEnvironmentForSnapshotFn != nil {
		return m.LockEnvironmentForSnapshotFn(ctx, id)
	}
	return nil
}

func (m *mockEnvVersionsQuerier) GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
	if m.GetEnvironmentFn != nil {
		return m.GetEnvironmentFn(ctx, id)
	}
	return db.GetEnvironmentRow{}, nil
}

func (m *mockEnvVersionsQuerier) ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	if m.ListProductsByEnvironmentFn != nil {
		return m.ListProductsByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockEnvVersionsQuerier) ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	if m.ListClustersByEnvironmentFn != nil {
		return m.ListClustersByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockEnvVersionsQuerier) CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
	if m.CreateEnvironmentVersionFn != nil {
		return m.CreateEnvironmentVersionFn(ctx, arg)
	}
	return db.AccountEnvironmentVersion{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func envVerTestUUID(b byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

func envVerTestTimestamp() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2025, 4, 1, 9, 30, 0, 0, time.UTC), Valid: true}
}

func envVerAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "test@solo.io", Role: "user"}))
}

func newEnvVerTestServer(mock *mockEnvVersionsQuerier) *Server {
	return NewServer(
		nil,
		slog.Default(),
		WithQueries(mock),
		WithTxBeginner(&mockTxBeginner{}),
		WithQueriesFactory(func(tx pgx.Tx) db.Querier { return mock }),
	)
}

// ---------------------------------------------------------------------------
// List tests
// ---------------------------------------------------------------------------

func TestListEnvironmentVersions_Success(t *testing.T) {
	envID := envVerTestUUID(10)
	userID := envVerTestUUID(50)
	ts := envVerTestTimestamp()

	mock := &mockEnvVersionsQuerier{
		ListEnvironmentVersionsFn: func(ctx context.Context, eID pgtype.UUID) ([]db.ListEnvironmentVersionsRow, error) {
			if eID != envID {
				t.Errorf("expected envID=%v, got %v", envID, eID)
			}
			return []db.ListEnvironmentVersionsRow{
				{
					ID:              envVerTestUUID(200),
					EnvironmentID:   envID,
					VersionNumber:   3,
					Description:     pgtype.Text{String: "added cluster", Valid: true},
					CreatedAt:       ts,
					CreatedByUserID: userID,
					CreatedByName:   pgtype.Text{String: "Alice", Valid: true},
				},
				{
					ID:              envVerTestUUID(201),
					EnvironmentID:   envID,
					VersionNumber:   2,
					CreatedAt:       ts,
					CreatedByUserID: userID,
					CreatedByName:   pgtype.Text{String: "Alice", Valid: true},
				},
				{
					ID:            envVerTestUUID(202),
					EnvironmentID: envID,
					VersionNumber: 1,
					Description:   pgtype.Text{String: "initial", Valid: true},
					CreatedAt:     ts,
				},
			}, nil
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/environments/"+envIDStr+"/versions", nil)
	req.SetPathValue("id", envIDStr)
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListEnvironmentVersions(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []EnvironmentVersionSummary
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 summaries, got %d", len(result))
	}

	// Descending order preserved from sqlc.
	if result[0].VersionNumber != 3 {
		t.Errorf("expected first summary version=3, got %d", result[0].VersionNumber)
	}
	if result[1].VersionNumber != 2 {
		t.Errorf("expected second summary version=2, got %d", result[1].VersionNumber)
	}
	if result[2].VersionNumber != 1 {
		t.Errorf("expected third summary version=1, got %d", result[2].VersionNumber)
	}

	if result[0].Description != "added cluster" {
		t.Errorf("expected description='added cluster', got %q", result[0].Description)
	}
	if result[0].CreatedBy == nil || result[0].CreatedBy.Name != "Alice" {
		t.Errorf("expected createdBy.Name='Alice', got %+v", result[0].CreatedBy)
	}

	// Version 2 has no description — omitted.
	if result[1].Description != "" {
		t.Errorf("expected empty description on v2, got %q", result[1].Description)
	}

	// Version 1 has no creator — nil.
	if result[2].CreatedBy != nil {
		t.Errorf("expected nil createdBy on v1, got %+v", result[2].CreatedBy)
	}

	if result[0].CreatedAt != ts.Time.Format(time.RFC3339) {
		t.Errorf("unexpected createdAt format: %q", result[0].CreatedAt)
	}
}

func TestListEnvironmentVersions_InvalidEnvironmentID(t *testing.T) {
	server := newEnvVerTestServer(&mockEnvVersionsQuerier{})

	req := httptest.NewRequest(http.MethodGet, "/api/environments/bad-uuid/versions", nil)
	req.SetPathValue("id", "bad-uuid")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListEnvironmentVersions(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Get-version (preview) tests
// ---------------------------------------------------------------------------

func TestGetEnvironmentVersion_Success(t *testing.T) {
	envID := envVerTestUUID(10)
	companyID := envVerTestUUID(20)
	userID := envVerTestUUID(50)
	ts := envVerTestTimestamp()

	productAID := envVerTestUUID(31)
	productBID := envVerTestUUID(32)
	clusterID := envVerTestUUID(41)

	snap := versioning.EnvironmentSnapshot{
		Environment: db.AccountEnvironment{
			ID:                envID,
			CompanyID:         companyID,
			Name:              "Production",
			IsProduction:      true,
			CloudProvider:     pgtype.Text{String: "AWS", Valid: true},
			Platform:          pgtype.Text{String: "EKS", Valid: true},
			KubernetesVersion: pgtype.Text{String: "1.29", Valid: true},
			NodeCount:         pgtype.Int4{Int32: 12, Valid: true},
			CreatedAt:         ts,
			UpdatedAt:         ts,
		},
		Products: []db.EnvironmentProduct{
			{
				ID:            productAID,
				EnvironmentID: envID,
				ProductName:   "Istio",
				IsSoloProduct: true,
				Features:      []string{"ambient", "ztunnel"},
				CreatedAt:     ts,
				UpdatedAt:     ts,
			},
			{
				ID:            productBID,
				EnvironmentID: envID,
				ProductName:   "kgateway",
				IsSoloProduct: true,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			},
		},
		Clusters: []db.EnvironmentCluster{
			{
				ID:                clusterID,
				EnvironmentID:     envID,
				Name:              "prod-us-east-1",
				Region:            pgtype.Text{String: "us-east-1", Valid: true},
				KubernetesVersion: pgtype.Text{String: "1.29", Valid: true},
				NodeCount:         pgtype.Int4{Int32: 6, Valid: true},
				CreatedAt:         ts,
				UpdatedAt:         ts,
			},
		},
	}
	snapBytes, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("failed to marshal snapshot: %v", err)
	}

	mock := &mockEnvVersionsQuerier{
		GetEnvironmentVersionFn: func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
			if arg.EnvironmentID != envID {
				t.Errorf("expected envID=%v, got %v", envID, arg.EnvironmentID)
			}
			if arg.VersionNumber != 2 {
				t.Errorf("expected versionNumber=2, got %d", arg.VersionNumber)
			}
			return db.GetEnvironmentVersionRow{
				ID:              envVerTestUUID(200),
				EnvironmentID:   envID,
				VersionNumber:   2,
				Snapshot:        snapBytes,
				Description:     pgtype.Text{String: "second revision", Valid: true},
				CreatedAt:       ts,
				CreatedByUserID: userID,
				CreatedByName:   pgtype.Text{String: "Bob", Valid: true},
			}, nil
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/environments/"+envIDStr+"/versions/2", nil)
	req.SetPathValue("id", envIDStr)
	req.SetPathValue("v", "2")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetEnvironmentVersion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result EnvironmentVersionDetail
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}

	if result.VersionNumber != 2 {
		t.Errorf("expected versionNumber=2, got %d", result.VersionNumber)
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

	// Environment shape.
	if result.Environment.Name != "Production" {
		t.Errorf("expected environment.Name='Production', got %q", result.Environment.Name)
	}
	if !result.Environment.IsProduction {
		t.Errorf("expected environment.IsProduction=true")
	}
	if result.Environment.CloudProvider == nil || *result.Environment.CloudProvider != "AWS" {
		t.Errorf("expected cloudProvider='AWS', got %+v", result.Environment.CloudProvider)
	}
	if result.Environment.NodeCount == nil || *result.Environment.NodeCount != 12 {
		t.Errorf("expected nodeCount=12, got %+v", result.Environment.NodeCount)
	}

	// Products.
	if len(result.Products) != 2 {
		t.Fatalf("expected 2 products, got %d", len(result.Products))
	}
	if result.Products[0].ProductName != "Istio" {
		t.Errorf("expected first product='Istio', got %q", result.Products[0].ProductName)
	}
	if len(result.Products[0].Features) != 2 {
		t.Errorf("expected 2 features on Istio, got %d", len(result.Products[0].Features))
	}
	// Nil features on the second product should become an empty slice in the
	// response.
	if result.Products[1].Features == nil {
		t.Errorf("expected non-nil features slice on kgateway, got nil")
	}

	// Clusters.
	if len(result.Clusters) != 1 {
		t.Fatalf("expected 1 cluster, got %d", len(result.Clusters))
	}
	if result.Clusters[0].Name != "prod-us-east-1" {
		t.Errorf("expected cluster name='prod-us-east-1', got %q", result.Clusters[0].Name)
	}
	if result.Clusters[0].Region == nil || *result.Clusters[0].Region != "us-east-1" {
		t.Errorf("expected region='us-east-1', got %+v", result.Clusters[0].Region)
	}
}

func TestGetEnvironmentVersion_NotFound(t *testing.T) {
	mock := &mockEnvVersionsQuerier{
		GetEnvironmentVersionFn: func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
			return db.GetEnvironmentVersionRow{}, pgx.ErrNoRows
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/environments/"+envIDStr+"/versions/99", nil)
	req.SetPathValue("id", envIDStr)
	req.SetPathValue("v", "99")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetEnvironmentVersion(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestGetEnvironmentVersion_InvalidVersion(t *testing.T) {
	server := newEnvVerTestServer(&mockEnvVersionsQuerier{})

	tests := []struct {
		name    string
		version string
	}{
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"negative", "-1"},
		{"empty", ""},
	}

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/environments/"+envIDStr+"/versions/"+tt.version, nil)
			req.SetPathValue("id", envIDStr)
			req.SetPathValue("v", tt.version)
			req = envVerAuthContext(req)
			w := httptest.NewRecorder()

			server.handleGetEnvironmentVersion(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

func TestGetEnvironmentVersion_InvalidEnvironmentID(t *testing.T) {
	server := newEnvVerTestServer(&mockEnvVersionsQuerier{})

	req := httptest.NewRequest(http.MethodGet, "/api/environments/bad-uuid/versions/1", nil)
	req.SetPathValue("id", "bad-uuid")
	req.SetPathValue("v", "1")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleGetEnvironmentVersion(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Revert tests
// ---------------------------------------------------------------------------

func TestRevertEnvironmentVersion_Success(t *testing.T) {
	envID := envVerTestUUID(10)
	companyID := envVerTestUUID(20)
	userID := envVerTestUUID(50)
	ts := envVerTestTimestamp()

	const targetVersion int32 = 3

	productAID := envVerTestUUID(31)
	productBID := envVerTestUUID(32)
	clusterID := envVerTestUUID(41)

	snap := versioning.EnvironmentSnapshot{
		Environment: db.AccountEnvironment{
			ID:                envID,
			CompanyID:         companyID,
			Name:              "Production-Restored",
			IsProduction:      true,
			CloudProvider:     pgtype.Text{String: "AWS", Valid: true},
			Platform:          pgtype.Text{String: "EKS", Valid: true},
			KubernetesVersion: pgtype.Text{String: "1.29", Valid: true},
			NodeCount:         pgtype.Int4{Int32: 12, Valid: true},
			CreatedAt:         ts,
			UpdatedAt:         ts,
		},
		Products: []db.EnvironmentProduct{
			{
				ID:            productAID,
				EnvironmentID: envID,
				ProductName:   "Istio",
				IsSoloProduct: true,
				Features:      []string{"ambient", "ztunnel"},
				DataplaneMode: pgtype.Text{String: "ambient", Valid: true},
				CreatedAt:     ts,
				UpdatedAt:     ts,
			},
			{
				ID:            productBID,
				EnvironmentID: envID,
				ProductName:   "kgateway",
				IsSoloProduct: true,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			},
		},
		Clusters: []db.EnvironmentCluster{
			{
				ID:                clusterID,
				EnvironmentID:     envID,
				Name:              "prod-us-east-1",
				Region:            pgtype.Text{String: "us-east-1", Valid: true},
				KubernetesVersion: pgtype.Text{String: "1.29", Valid: true},
				NodeCount:         pgtype.Int4{Int32: 6, Valid: true},
				Cni:               pgtype.Text{String: "cilium", Valid: true},
				CreatedAt:         ts,
				UpdatedAt:         ts,
			},
		},
	}
	snapBytes, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("failed to marshal snapshot: %v", err)
	}

	var (
		gotUpdateName            string
		gotUpdateIsProd          pgtype.Bool
		gotUpdateUser            pgtype.UUID
		deleteProductsCalled     int
		deleteClustersCalled     int
		productInserts           []db.InsertProductSnapshotParams
		clusterInserts           []db.InsertClusterSnapshotParams
		lockCalled               int
		gotSnapshotDesc          pgtype.Text
		gotSnapshotUser          pgtype.UUID
		createVersionCalls       int
		fetchedFullVersionNumber int32
	)

	mock := &mockEnvVersionsQuerier{
		GetEnvironmentVersionFn: func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
			if arg.EnvironmentID != envID {
				t.Errorf("expected envID=%v, got %v", envID, arg.EnvironmentID)
			}
			// First call: target version. Second call: re-fetch the new version
			// to enrich the response with creator name.
			if arg.VersionNumber == targetVersion {
				return db.GetEnvironmentVersionRow{
					ID:              envVerTestUUID(200),
					EnvironmentID:   envID,
					VersionNumber:   targetVersion,
					Snapshot:        snapBytes,
					Description:     pgtype.Text{String: "third revision", Valid: true},
					CreatedAt:       ts,
					CreatedByUserID: userID,
					CreatedByName:   pgtype.Text{String: "Alice", Valid: true},
				}, nil
			}
			fetchedFullVersionNumber = arg.VersionNumber
			return db.GetEnvironmentVersionRow{
				ID:              envVerTestUUID(220),
				EnvironmentID:   envID,
				VersionNumber:   arg.VersionNumber,
				Snapshot:        snapBytes,
				Description:     pgtype.Text{String: "Reverted to v3", Valid: true},
				CreatedAt:       ts,
				CreatedByUserID: userID,
				CreatedByName:   pgtype.Text{String: "Reverter", Valid: true},
			}, nil
		},
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID}, nil
		},
		UpdateEnvironmentFn: func(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error) {
			if arg.ID != envID {
				t.Errorf("update env: expected envID=%v, got %v", envID, arg.ID)
			}
			gotUpdateName = arg.Name.String
			gotUpdateIsProd = arg.IsProduction
			gotUpdateUser = arg.UpdatedByUserID
			return db.AccountEnvironment{ID: envID, CompanyID: companyID, Name: arg.Name.String, IsProduction: arg.IsProduction.Bool}, nil
		},
		DeleteProductsByEnvironmentFn: func(ctx context.Context, eID pgtype.UUID) error {
			deleteProductsCalled++
			if eID != envID {
				t.Errorf("delete products: expected envID=%v, got %v", envID, eID)
			}
			return nil
		},
		InsertProductSnapshotFn: func(ctx context.Context, arg db.InsertProductSnapshotParams) (db.EnvironmentProduct, error) {
			productInserts = append(productInserts, arg)
			return db.EnvironmentProduct{ID: arg.ID, EnvironmentID: arg.EnvironmentID, ProductName: arg.ProductName}, nil
		},
		DeleteClustersByEnvironmentFn: func(ctx context.Context, eID pgtype.UUID) error {
			deleteClustersCalled++
			if eID != envID {
				t.Errorf("delete clusters: expected envID=%v, got %v", envID, eID)
			}
			return nil
		},
		InsertClusterSnapshotFn: func(ctx context.Context, arg db.InsertClusterSnapshotParams) (db.EnvironmentCluster, error) {
			clusterInserts = append(clusterInserts, arg)
			return db.EnvironmentCluster{ID: arg.ID, EnvironmentID: arg.EnvironmentID, Name: arg.Name}, nil
		},
		LockEnvironmentForSnapshotFn: func(ctx context.Context, id pgtype.UUID) error {
			lockCalled++
			if id != envID {
				t.Errorf("lock: expected envID=%v, got %v", envID, id)
			}
			return nil
		},
		GetEnvironmentFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{
				ID:           envID,
				CompanyID:    companyID,
				Name:         "Production-Restored",
				IsProduction: true,
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		ListProductsByEnvironmentFn: func(ctx context.Context, eID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
			return []db.ListProductsByEnvironmentRow{
				{ID: productAID, EnvironmentID: envID, ProductName: "Istio", IsSoloProduct: true},
				{ID: productBID, EnvironmentID: envID, ProductName: "kgateway", IsSoloProduct: true},
			}, nil
		},
		ListClustersByEnvironmentFn: func(ctx context.Context, eID pgtype.UUID) ([]db.EnvironmentCluster, error) {
			return []db.EnvironmentCluster{
				{ID: clusterID, EnvironmentID: envID, Name: "prod-us-east-1"},
			}, nil
		},
		CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			createVersionCalls++
			gotSnapshotDesc = arg.Description
			gotSnapshotUser = arg.CreatedByUserID
			return db.AccountEnvironmentVersion{
				ID:              envVerTestUUID(210),
				EnvironmentID:   arg.EnvironmentID,
				VersionNumber:   7,
				Snapshot:        arg.Snapshot,
				Description:     arg.Description,
				CreatedAt:       ts,
				CreatedByUserID: arg.CreatedByUserID,
			}, nil
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/versions/3/revert", nil)
	req.SetPathValue("id", envIDStr)
	req.SetPathValue("v", "3")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertEnvironmentVersion(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	// UpdateEnvironment was called with the snapshot's name and is_production.
	if gotUpdateName != "Production-Restored" {
		t.Errorf("expected update name=Production-Restored, got %q", gotUpdateName)
	}
	if !gotUpdateIsProd.Valid || !gotUpdateIsProd.Bool {
		t.Errorf("expected update is_production=true (Valid=true), got %+v", gotUpdateIsProd)
	}
	if gotUpdateUser != userID {
		t.Errorf("expected update user=%v, got %v", userID, gotUpdateUser)
	}

	// Products: delete called once, then exactly len(snap.Products) inserts.
	if deleteProductsCalled != 1 {
		t.Errorf("expected DeleteProductsByEnvironment to be called once, got %d", deleteProductsCalled)
	}
	if len(productInserts) != len(snap.Products) {
		t.Fatalf("expected %d product inserts, got %d", len(snap.Products), len(productInserts))
	}
	if productInserts[0].ProductName != "Istio" {
		t.Errorf("expected first product=Istio, got %q", productInserts[0].ProductName)
	}
	if !productInserts[0].DataplaneMode.Valid || productInserts[0].DataplaneMode.String != "ambient" {
		t.Errorf("expected dataplane_mode=ambient restored, got %+v", productInserts[0].DataplaneMode)
	}
	if productInserts[1].ProductName != "kgateway" {
		t.Errorf("expected second product=kgateway, got %q", productInserts[1].ProductName)
	}

	// Clusters: delete called once, then exactly len(snap.Clusters) inserts.
	if deleteClustersCalled != 1 {
		t.Errorf("expected DeleteClustersByEnvironment to be called once, got %d", deleteClustersCalled)
	}
	if len(clusterInserts) != len(snap.Clusters) {
		t.Fatalf("expected %d cluster inserts, got %d", len(snap.Clusters), len(clusterInserts))
	}
	if clusterInserts[0].Name != "prod-us-east-1" {
		t.Errorf("expected cluster name=prod-us-east-1, got %q", clusterInserts[0].Name)
	}
	if !clusterInserts[0].Cni.Valid || clusterInserts[0].Cni.String != "cilium" {
		t.Errorf("expected cni=cilium restored, got %+v", clusterInserts[0].Cni)
	}

	// Snapshot was created with the revert description.
	if lockCalled != 1 {
		t.Errorf("expected lock to be called once, got %d", lockCalled)
	}
	if createVersionCalls != 1 {
		t.Errorf("expected CreateEnvironmentVersion to be called once, got %d", createVersionCalls)
	}
	if !gotSnapshotDesc.Valid || gotSnapshotDesc.String != "Reverted to v3" {
		t.Errorf("expected snapshot description=%q, got %+v", "Reverted to v3", gotSnapshotDesc)
	}
	if gotSnapshotUser != userID {
		t.Errorf("expected snapshot user=%v, got %v", userID, gotSnapshotUser)
	}

	// Response: 201 with the new version number and creator name.
	var result EnvironmentVersionSummary
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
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
	if fetchedFullVersionNumber != 7 {
		t.Errorf("expected re-fetch of new version 7, got %d", fetchedFullVersionNumber)
	}
}

func TestRevertEnvironmentVersion_VersionNotFound(t *testing.T) {
	mock := &mockEnvVersionsQuerier{
		GetEnvironmentVersionFn: func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
			return db.GetEnvironmentVersionRow{}, pgx.ErrNoRows
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/versions/99/revert", nil)
	req.SetPathValue("id", envIDStr)
	req.SetPathValue("v", "99")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertEnvironmentVersion(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestRevertEnvironmentVersion_InvalidVersion(t *testing.T) {
	server := newEnvVerTestServer(&mockEnvVersionsQuerier{})

	tests := []struct {
		name    string
		version string
	}{
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"negative", "-1"},
		{"empty", ""},
	}

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/versions/"+tt.version+"/revert", nil)
			req.SetPathValue("id", envIDStr)
			req.SetPathValue("v", tt.version)
			req = envVerAuthContext(req)
			w := httptest.NewRecorder()

			server.handleRevertEnvironmentVersion(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

func TestRevertEnvironmentVersion_InvalidEnvironmentID(t *testing.T) {
	server := newEnvVerTestServer(&mockEnvVersionsQuerier{})

	req := httptest.NewRequest(http.MethodPost, "/api/environments/bad-uuid/versions/1/revert", nil)
	req.SetPathValue("id", "bad-uuid")
	req.SetPathValue("v", "1")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertEnvironmentVersion(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestRevertEnvironmentVersion_SnapshotParseFailure(t *testing.T) {
	envID := envVerTestUUID(10)
	ts := envVerTestTimestamp()

	mock := &mockEnvVersionsQuerier{
		GetEnvironmentVersionFn: func(ctx context.Context, arg db.GetEnvironmentVersionParams) (db.GetEnvironmentVersionRow, error) {
			return db.GetEnvironmentVersionRow{
				ID:            envVerTestUUID(200),
				EnvironmentID: envID,
				VersionNumber: 1,
				// Junk bytes — won't unmarshal as EnvironmentSnapshot.
				Snapshot:  []byte("{not valid json"),
				CreatedAt: ts,
			}, nil
		},
	}

	server := newEnvVerTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/versions/1/revert", nil)
	req.SetPathValue("id", envIDStr)
	req.SetPathValue("v", "1")
	req = envVerAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRevertEnvironmentVersion(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s", http.StatusInternalServerError, w.Code, w.Body.String())
	}
}
