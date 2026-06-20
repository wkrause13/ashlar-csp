package api

import (
	"bytes"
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
// Mock querier
// ---------------------------------------------------------------------------

type mockEnvironmentQuerier struct {
	db.Querier
	ListEnvironmentsByCompanyFn             func(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error)
	ListProductsByCompanyEnvironmentsFn     func(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListProductsByCompanyEnvironmentsRow, error)
	ListClustersByCompanyEnvironmentsFn     func(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentCluster, error)
	ListTeamsByCompanyEnvironmentsFn        func(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListTeamsByCompanyEnvironmentsRow, error)
	ListFeatureUsageByCompanyEnvironmentsFn func(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentFeatureUsage, error)
	CreateEnvironmentFn                     func(ctx context.Context, arg db.CreateEnvironmentParams) (db.AccountEnvironment, error)
	GetEnvironmentFn                        func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	UpdateEnvironmentFn                     func(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error)
	DeleteEnvironmentFn                     func(ctx context.Context, id pgtype.UUID) error
	CreateProductFn                         func(ctx context.Context, arg db.CreateProductParams) (db.EnvironmentProduct, error)
	UpdateProductFn                         func(ctx context.Context, arg db.UpdateProductParams) (db.EnvironmentProduct, error)
	DeleteProductFn                         func(ctx context.Context, id pgtype.UUID) error
	CreateClusterFn                         func(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error)
	UpdateClusterFn                         func(ctx context.Context, arg db.UpdateClusterParams) (db.EnvironmentCluster, error)
	DeleteClusterFn                         func(ctx context.Context, id pgtype.UUID) error
	GetUserByEmailFn                        func(ctx context.Context, email string) (db.User, error)
	GetEnvironmentCompanyIDFn               func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
	GetProductCompanyIDFn                   func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
	GetClusterCompanyIDFn                   func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
	GetEnvironmentIDForProductFn            func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
	GetEnvironmentIDForClusterFn            func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
	LockEnvironmentForSnapshotFn            func(ctx context.Context, id pgtype.UUID) error
	ListProductsByEnvironmentFn             func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironmentFn             func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	CreateEnvironmentVersionFn              func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
}

func (m *mockEnvironmentQuerier) ListEnvironmentsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
	if m.ListEnvironmentsByCompanyFn != nil {
		return m.ListEnvironmentsByCompanyFn(ctx, companyID)
	}
	return []db.ListEnvironmentsByCompanyRow{}, nil
}

func (m *mockEnvironmentQuerier) ListProductsByCompanyEnvironments(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListProductsByCompanyEnvironmentsRow, error) {
	if m.ListProductsByCompanyEnvironmentsFn != nil {
		return m.ListProductsByCompanyEnvironmentsFn(ctx, envIDs)
	}
	return []db.ListProductsByCompanyEnvironmentsRow{}, nil
}

func (m *mockEnvironmentQuerier) ListClustersByCompanyEnvironments(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentCluster, error) {
	if m.ListClustersByCompanyEnvironmentsFn != nil {
		return m.ListClustersByCompanyEnvironmentsFn(ctx, envIDs)
	}
	return []db.EnvironmentCluster{}, nil
}

func (m *mockEnvironmentQuerier) ListTeamsByCompanyEnvironments(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListTeamsByCompanyEnvironmentsRow, error) {
	if m.ListTeamsByCompanyEnvironmentsFn != nil {
		return m.ListTeamsByCompanyEnvironmentsFn(ctx, envIDs)
	}
	return []db.ListTeamsByCompanyEnvironmentsRow{}, nil
}

func (m *mockEnvironmentQuerier) ListFeatureUsageByCompanyEnvironments(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentFeatureUsage, error) {
	if m.ListFeatureUsageByCompanyEnvironmentsFn != nil {
		return m.ListFeatureUsageByCompanyEnvironmentsFn(ctx, envIDs)
	}
	return []db.EnvironmentFeatureUsage{}, nil
}

func (m *mockEnvironmentQuerier) GetEnvironmentCompanyID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetEnvironmentCompanyIDFn != nil {
		return m.GetEnvironmentCompanyIDFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

func (m *mockEnvironmentQuerier) GetProductCompanyID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetProductCompanyIDFn != nil {
		return m.GetProductCompanyIDFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

func (m *mockEnvironmentQuerier) GetClusterCompanyID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetClusterCompanyIDFn != nil {
		return m.GetClusterCompanyIDFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

func (m *mockEnvironmentQuerier) CreateEnvironment(ctx context.Context, arg db.CreateEnvironmentParams) (db.AccountEnvironment, error) {
	if m.CreateEnvironmentFn != nil {
		return m.CreateEnvironmentFn(ctx, arg)
	}
	return db.AccountEnvironment{}, nil
}

func (m *mockEnvironmentQuerier) GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
	if m.GetEnvironmentFn != nil {
		return m.GetEnvironmentFn(ctx, id)
	}
	return db.GetEnvironmentRow{}, nil
}

func (m *mockEnvironmentQuerier) UpdateEnvironment(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error) {
	if m.UpdateEnvironmentFn != nil {
		return m.UpdateEnvironmentFn(ctx, arg)
	}
	return db.AccountEnvironment{}, nil
}

func (m *mockEnvironmentQuerier) DeleteEnvironment(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteEnvironmentFn != nil {
		return m.DeleteEnvironmentFn(ctx, id)
	}
	return nil
}

func (m *mockEnvironmentQuerier) CreateProduct(ctx context.Context, arg db.CreateProductParams) (db.EnvironmentProduct, error) {
	if m.CreateProductFn != nil {
		return m.CreateProductFn(ctx, arg)
	}
	return db.EnvironmentProduct{}, nil
}

func (m *mockEnvironmentQuerier) UpdateProduct(ctx context.Context, arg db.UpdateProductParams) (db.EnvironmentProduct, error) {
	if m.UpdateProductFn != nil {
		return m.UpdateProductFn(ctx, arg)
	}
	return db.EnvironmentProduct{}, nil
}

func (m *mockEnvironmentQuerier) DeleteProduct(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteProductFn != nil {
		return m.DeleteProductFn(ctx, id)
	}
	return nil
}

func (m *mockEnvironmentQuerier) CreateCluster(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error) {
	if m.CreateClusterFn != nil {
		return m.CreateClusterFn(ctx, arg)
	}
	return db.EnvironmentCluster{}, nil
}

func (m *mockEnvironmentQuerier) UpdateCluster(ctx context.Context, arg db.UpdateClusterParams) (db.EnvironmentCluster, error) {
	if m.UpdateClusterFn != nil {
		return m.UpdateClusterFn(ctx, arg)
	}
	return db.EnvironmentCluster{}, nil
}

func (m *mockEnvironmentQuerier) DeleteCluster(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteClusterFn != nil {
		return m.DeleteClusterFn(ctx, id)
	}
	return nil
}

func (m *mockEnvironmentQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, nil
}

func (m *mockEnvironmentQuerier) GetEnvironmentIDForProduct(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetEnvironmentIDForProductFn != nil {
		return m.GetEnvironmentIDForProductFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

func (m *mockEnvironmentQuerier) GetEnvironmentIDForCluster(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetEnvironmentIDForClusterFn != nil {
		return m.GetEnvironmentIDForClusterFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

// LockEnvironmentForSnapshot / ListProductsByEnvironment /
// ListClustersByEnvironment / CreateEnvironmentVersion are called by the
// versioning.SnapshotEnvironment helper. Defaults return zero values so
// existing tests don't have to opt-in.

func (m *mockEnvironmentQuerier) LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.LockEnvironmentForSnapshotFn != nil {
		return m.LockEnvironmentForSnapshotFn(ctx, id)
	}
	return nil
}

func (m *mockEnvironmentQuerier) ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	if m.ListProductsByEnvironmentFn != nil {
		return m.ListProductsByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockEnvironmentQuerier) ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	if m.ListClustersByEnvironmentFn != nil {
		return m.ListClustersByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockEnvironmentQuerier) CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
	if m.CreateEnvironmentVersionFn != nil {
		return m.CreateEnvironmentVersionFn(ctx, arg)
	}
	return db.AccountEnvironmentVersion{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func envTestUUID(id byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{id, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

func envTestTimestamp() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC), Valid: true}
}

func envTestText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func envTestInt4(v int32) pgtype.Int4 {
	return pgtype.Int4{Int32: v, Valid: true}
}

func envAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "test@solo.io", Role: "user"}))
}

// newEnvTestServer builds a Server backed by the given mock querier. It wires
// a no-op tx beginner and a queries factory that returns the same mock so
// transactional code paths in environment handlers exercise the test
// expectations rather than a real DB.
func newEnvTestServer(mock *mockEnvironmentQuerier) *Server {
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

func TestEnvironmentListSuccess(t *testing.T) {
	companyID := envTestUUID(1)
	envID1 := envTestUUID(10)
	envID2 := envTestUUID(11)
	productID := envTestUUID(20)
	clusterID := envTestUUID(30)
	teamID := envTestUUID(40)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		ListEnvironmentsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
			return []db.ListEnvironmentsByCompanyRow{
				{
					ID:            envID1,
					CompanyID:     companyID,
					Name:          "Production",
					CloudProvider: envTestText("AWS"),
					Platform:      envTestText("EKS"),
					CreatedAt:     ts,
					UpdatedAt:     ts,
				},
				{
					ID:            envID2,
					CompanyID:     companyID,
					Name:          "Staging",
					CloudProvider: envTestText("GCP"),
					CreatedAt:     ts,
					UpdatedAt:     ts,
				},
			}, nil
		},
		ListProductsByCompanyEnvironmentsFn: func(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListProductsByCompanyEnvironmentsRow, error) {
			return []db.ListProductsByCompanyEnvironmentsRow{
				{
					ID:            productID,
					EnvironmentID: envID1,
					ProductName:   "Istio",
					IsSoloProduct: true,
					Features:      []string{"mtls", "traffic-management"},
					CreatedAt:     ts,
					UpdatedAt:     ts,
				},
			}, nil
		},
		ListClustersByCompanyEnvironmentsFn: func(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentCluster, error) {
			return []db.EnvironmentCluster{
				{
					ID:            clusterID,
					EnvironmentID: envID1,
					Name:          "prod-us-east-1",
					Region:        envTestText("us-east-1"),
					NodeCount:     envTestInt4(10),
					CreatedAt:     ts,
					UpdatedAt:     ts,
				},
			}, nil
		},
		ListTeamsByCompanyEnvironmentsFn: func(ctx context.Context, envIDs []pgtype.UUID) ([]db.ListTeamsByCompanyEnvironmentsRow, error) {
			return []db.ListTeamsByCompanyEnvironmentsRow{
				{
					ID:            teamID,
					EnvironmentID: envID1,
					Name:          "Platform Team",
					Function:      envTestText("engineering"),
					Relationship:  "owner",
				},
			}, nil
		},
		ListFeatureUsageByCompanyEnvironmentsFn: func(ctx context.Context, envIDs []pgtype.UUID) ([]db.EnvironmentFeatureUsage, error) {
			return []db.EnvironmentFeatureUsage{}, nil
		},
	}

	server := newEnvTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/environments", nil)
	req.SetPathValue("id", companyIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListEnvironments(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []EnvironmentResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 environments, got %d", len(result))
	}

	// First environment should have 1 product, 1 cluster, 1 team
	if result[0].Name != "Production" {
		t.Errorf("expected name 'Production', got %q", result[0].Name)
	}
	if len(result[0].Products) != 1 {
		t.Errorf("expected 1 product, got %d", len(result[0].Products))
	}
	if len(result[0].Clusters) != 1 {
		t.Errorf("expected 1 cluster, got %d", len(result[0].Clusters))
	}
	if len(result[0].Teams) != 1 {
		t.Errorf("expected 1 team, got %d", len(result[0].Teams))
	}

	// Second environment should have empty nested arrays
	if result[1].Name != "Staging" {
		t.Errorf("expected name 'Staging', got %q", result[1].Name)
	}
	if len(result[1].Products) != 0 {
		t.Errorf("expected 0 products, got %d", len(result[1].Products))
	}
	if len(result[1].Clusters) != 0 {
		t.Errorf("expected 0 clusters, got %d", len(result[1].Clusters))
	}
	if len(result[1].Teams) != 0 {
		t.Errorf("expected 0 teams, got %d", len(result[1].Teams))
	}

	// Verify product details
	prod := result[0].Products[0]
	if prod.ProductName != "Istio" {
		t.Errorf("expected product name 'Istio', got %q", prod.ProductName)
	}
	if !prod.IsSoloProduct {
		t.Error("expected isSoloProduct to be true")
	}
	if len(prod.Features) != 2 {
		t.Errorf("expected 2 features, got %d", len(prod.Features))
	}

	// Verify cluster details
	cluster := result[0].Clusters[0]
	if cluster.Name != "prod-us-east-1" {
		t.Errorf("expected cluster name 'prod-us-east-1', got %q", cluster.Name)
	}

	// Verify team details
	team := result[0].Teams[0]
	if team.Name != "Platform Team" {
		t.Errorf("expected team name 'Platform Team', got %q", team.Name)
	}
	if team.Relationship != "owner" {
		t.Errorf("expected relationship 'owner', got %q", team.Relationship)
	}
}

func TestEnvironmentListEmpty(t *testing.T) {
	mock := &mockEnvironmentQuerier{
		ListEnvironmentsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
			return []db.ListEnvironmentsByCompanyRow{}, nil
		},
	}

	server := newEnvTestServer(mock)

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/environments", nil)
	req.SetPathValue("id", companyIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListEnvironments(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []EnvironmentResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 0 {
		t.Fatalf("expected empty array, got %d items", len(result))
	}
}

func TestEnvironmentCreateSuccess(t *testing.T) {
	companyID := envTestUUID(1)
	envID := envTestUUID(10)
	userID := envTestUUID(50)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		CreateEnvironmentFn: func(ctx context.Context, arg db.CreateEnvironmentParams) (db.AccountEnvironment, error) {
			return db.AccountEnvironment{
				ID:            envID,
				CompanyID:     companyID,
				Name:          arg.Name,
				CloudProvider: arg.CloudProvider,
				Platform:      arg.Platform,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"name":"Production","cloudProvider":"AWS","platform":"EKS"}`
	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/environments", bytes.NewBufferString(body))
	req.SetPathValue("id", companyIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateEnvironment(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var result EnvironmentResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Name != "Production" {
		t.Errorf("expected name 'Production', got %q", result.Name)
	}
	if result.CloudProvider == nil || *result.CloudProvider != "AWS" {
		t.Errorf("expected cloudProvider 'AWS', got %v", result.CloudProvider)
	}
	if len(result.Products) != 0 {
		t.Errorf("expected empty products, got %d", len(result.Products))
	}
	if len(result.Clusters) != 0 {
		t.Errorf("expected empty clusters, got %d", len(result.Clusters))
	}
	if len(result.Teams) != 0 {
		t.Errorf("expected empty teams, got %d", len(result.Teams))
	}
}

func TestEnvironmentCreateMissingName(t *testing.T) {
	mock := &mockEnvironmentQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: envTestUUID(50), Email: email}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"cloudProvider":"AWS"}`
	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/environments", bytes.NewBufferString(body))
	req.SetPathValue("id", companyIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateEnvironment(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestEnvironmentCreateInvalidCompanyID(t *testing.T) {
	server := newEnvTestServer(&mockEnvironmentQuerier{})

	body := `{"name":"Production"}`
	req := httptest.NewRequest(http.MethodPost, "/api/companies/not-a-uuid/environments", bytes.NewBufferString(body))
	req.SetPathValue("id", "not-a-uuid")
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateEnvironment(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestEnvironmentUpdateSuccess(t *testing.T) {
	envID := envTestUUID(10)
	companyID := envTestUUID(1)
	userID := envTestUUID(50)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		UpdateEnvironmentFn: func(ctx context.Context, arg db.UpdateEnvironmentParams) (db.AccountEnvironment, error) {
			return db.AccountEnvironment{
				ID:            envID,
				CompanyID:     companyID,
				Name:          "Production Updated",
				CloudProvider: envTestText("GCP"),
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"name":"Production Updated","cloudProvider":"GCP"}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPut, "/api/environments/"+envIDStr, bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleUpdateEnvironment(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result EnvironmentResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Name != "Production Updated" {
		t.Errorf("expected name 'Production Updated', got %q", result.Name)
	}
	if result.CloudProvider == nil || *result.CloudProvider != "GCP" {
		t.Errorf("expected cloudProvider 'GCP', got %v", result.CloudProvider)
	}
}

func TestEnvironmentDeleteSuccess(t *testing.T) {
	deleteCalled := false
	mock := &mockEnvironmentQuerier{
		DeleteEnvironmentFn: func(ctx context.Context, id pgtype.UUID) error {
			deleteCalled = true
			return nil
		},
	}

	server := newEnvTestServer(mock)

	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodDelete, "/api/environments/"+envIDStr, nil)
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleDeleteEnvironment(w, req)

	// handleDeleteEnvironment returns 200 with a message
	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !deleteCalled {
		t.Error("expected DeleteEnvironment to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Environment deleted" {
		t.Errorf("expected message 'Environment deleted', got %q", result["message"])
	}
}

func TestEnvironmentCreateProductSuccess(t *testing.T) {
	envID := envTestUUID(10)
	productID := envTestUUID(20)
	userID := envTestUUID(50)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		CreateProductFn: func(ctx context.Context, arg db.CreateProductParams) (db.EnvironmentProduct, error) {
			return db.EnvironmentProduct{
				ID:            productID,
				EnvironmentID: envID,
				ProductName:   arg.ProductName,
				IsSoloProduct: arg.IsSoloProduct,
				Features:      arg.Features,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"productName":"Gloo Gateway","isSoloProduct":true,"features":["rate-limiting","auth"]}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/products", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateProduct(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var result EnvironmentProductResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.ProductName != "Gloo Gateway" {
		t.Errorf("expected productName 'Gloo Gateway', got %q", result.ProductName)
	}
	if !result.IsSoloProduct {
		t.Error("expected isSoloProduct to be true")
	}
	if len(result.Features) != 2 {
		t.Errorf("expected 2 features, got %d", len(result.Features))
	}
}

func TestEnvironmentCreateClusterSuccess(t *testing.T) {
	envID := envTestUUID(10)
	clusterID := envTestUUID(30)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		CreateClusterFn: func(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error) {
			return db.EnvironmentCluster{
				ID:            clusterID,
				EnvironmentID: envID,
				Name:          arg.Name,
				Region:        arg.Region,
				NodeCount:     arg.NodeCount,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"name":"prod-cluster-1","region":"us-west-2","nodeCount":5}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/clusters", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateCluster(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var result EnvironmentClusterResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Name != "prod-cluster-1" {
		t.Errorf("expected name 'prod-cluster-1', got %q", result.Name)
	}
	if result.Region == nil || *result.Region != "us-west-2" {
		t.Errorf("expected region 'us-west-2', got %v", result.Region)
	}
}

func TestEnvironmentCreateClusterCapacityMetrics(t *testing.T) {
	envID := envTestUUID(10)
	clusterID := envTestUUID(30)
	ts := envTestTimestamp()

	var captured db.CreateClusterParams
	mock := &mockEnvironmentQuerier{
		CreateClusterFn: func(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error) {
			captured = arg
			return db.EnvironmentCluster{
				ID:                 clusterID,
				EnvironmentID:      envID,
				Name:               arg.Name,
				Region:             arg.Region,
				NodeCount:          arg.NodeCount,
				CpuCores:           arg.CpuCores,
				MemoryGib:          arg.MemoryGib,
				PodCount:           arg.PodCount,
				NamespaceCount:     arg.NamespaceCount,
				CallVolumeEstimate: arg.CallVolumeEstimate,
				CreatedAt:          ts,
				UpdatedAt:          ts,
			}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{
        "name": "prod-cluster-1",
        "nodeCount": 5,
        "cpuCores": 96,
        "memoryGiB": 384,
        "podCount": 1200,
        "namespaceCount": 42,
        "callVolumeEstimate": "~7-8k RPS peak"
    }`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/clusters", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateCluster(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	// Verify the params handed to the DB layer carry the new fields.
	if !captured.CpuCores.Valid || captured.CpuCores.Int32 != 96 {
		t.Errorf("expected CpuCores=96, got %+v", captured.CpuCores)
	}
	if !captured.MemoryGib.Valid || captured.MemoryGib.Int32 != 384 {
		t.Errorf("expected MemoryGib=384, got %+v", captured.MemoryGib)
	}
	if !captured.PodCount.Valid || captured.PodCount.Int32 != 1200 {
		t.Errorf("expected PodCount=1200, got %+v", captured.PodCount)
	}
	if !captured.NamespaceCount.Valid || captured.NamespaceCount.Int32 != 42 {
		t.Errorf("expected NamespaceCount=42, got %+v", captured.NamespaceCount)
	}
	if !captured.CallVolumeEstimate.Valid || captured.CallVolumeEstimate.String != "~7-8k RPS peak" {
		t.Errorf("expected CallVolumeEstimate='~7-8k RPS peak', got %+v", captured.CallVolumeEstimate)
	}

	// Verify the response body round-trips the values.
	var result EnvironmentClusterResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result.CPUCores == nil || *result.CPUCores != 96 {
		t.Errorf("expected response cpuCores=96, got %v", result.CPUCores)
	}
	if result.MemoryGiB == nil || *result.MemoryGiB != 384 {
		t.Errorf("expected response memoryGiB=384, got %v", result.MemoryGiB)
	}
	if result.PodCount == nil || *result.PodCount != 1200 {
		t.Errorf("expected response podCount=1200, got %v", result.PodCount)
	}
	if result.NamespaceCount == nil || *result.NamespaceCount != 42 {
		t.Errorf("expected response namespaceCount=42, got %v", result.NamespaceCount)
	}
	if result.CallVolumeEstimate == nil || *result.CallVolumeEstimate != "~7-8k RPS peak" {
		t.Errorf("expected response callVolumeEstimate='~7-8k RPS peak', got %v", result.CallVolumeEstimate)
	}
}

func TestEnvironmentCreateClusterCapacityMetricsOmitted(t *testing.T) {
	envID := envTestUUID(10)
	clusterID := envTestUUID(30)
	ts := envTestTimestamp()

	mock := &mockEnvironmentQuerier{
		CreateClusterFn: func(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error) {
			return db.EnvironmentCluster{
				ID:            clusterID,
				EnvironmentID: envID,
				Name:          arg.Name,
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}
	server := newEnvTestServer(mock)

	body := `{"name":"bare-cluster"}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/clusters", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateCluster(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var result EnvironmentClusterResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result.CPUCores != nil || result.MemoryGiB != nil || result.PodCount != nil || result.NamespaceCount != nil || result.CallVolumeEstimate != nil {
		t.Errorf("expected nil capacity fields when omitted, got cpu=%v mem=%v pods=%v ns=%v call=%v",
			result.CPUCores, result.MemoryGiB, result.PodCount, result.NamespaceCount, result.CallVolumeEstimate)
	}
}

func TestEnvironmentInvalidUUID(t *testing.T) {
	server := newEnvTestServer(&mockEnvironmentQuerier{})

	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		handler func(*Server, http.ResponseWriter, *http.Request)
	}{
		{
			name:    "list environments with invalid company ID",
			method:  http.MethodGet,
			path:    "/api/companies/bad-uuid/environments",
			handler: (*Server).handleListEnvironments,
		},
		{
			name:    "create environment with invalid company ID",
			method:  http.MethodPost,
			path:    "/api/companies/bad-uuid/environments",
			body:    `{"name":"Test"}`,
			handler: (*Server).handleCreateEnvironment,
		},
		{
			name:    "update environment with invalid ID",
			method:  http.MethodPut,
			path:    "/api/environments/bad-uuid",
			body:    `{"name":"Test"}`,
			handler: (*Server).handleUpdateEnvironment,
		},
		{
			name:    "delete environment with invalid ID",
			method:  http.MethodDelete,
			path:    "/api/environments/bad-uuid",
			handler: (*Server).handleDeleteEnvironment,
		},
		{
			name:    "create product with invalid environment ID",
			method:  http.MethodPost,
			path:    "/api/environments/bad-uuid/products",
			body:    `{"productName":"Istio"}`,
			handler: (*Server).handleCreateProduct,
		},
		{
			name:    "create cluster with invalid environment ID",
			method:  http.MethodPost,
			path:    "/api/environments/bad-uuid/clusters",
			body:    `{"name":"cluster-1"}`,
			handler: (*Server).handleCreateCluster,
		},
		{
			name:    "update product with invalid ID",
			method:  http.MethodPut,
			path:    "/api/environment-products/bad-uuid",
			body:    `{"productName":"Updated"}`,
			handler: (*Server).handleUpdateProduct,
		},
		{
			name:    "delete product with invalid ID",
			method:  http.MethodDelete,
			path:    "/api/environment-products/bad-uuid",
			handler: (*Server).handleDeleteProduct,
		},
		{
			name:    "update cluster with invalid ID",
			method:  http.MethodPut,
			path:    "/api/environment-clusters/bad-uuid",
			body:    `{"name":"Updated"}`,
			handler: (*Server).handleUpdateCluster,
		},
		{
			name:    "delete cluster with invalid ID",
			method:  http.MethodDelete,
			path:    "/api/environment-clusters/bad-uuid",
			handler: (*Server).handleDeleteCluster,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Buffer
			if tt.body != "" {
				bodyReader = bytes.NewBufferString(tt.body)
			} else {
				bodyReader = bytes.NewBuffer(nil)
			}
			req := httptest.NewRequest(tt.method, tt.path, bodyReader)
			req.SetPathValue("id", "bad-uuid")
			req = envAuthContext(req)
			w := httptest.NewRecorder()

			tt.handler(server, w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Snapshot wiring tests
// ---------------------------------------------------------------------------

func TestEnvironmentCreateSnapshotsVersion(t *testing.T) {
	envID := envTestUUID(10)
	companyID := envTestUUID(1)
	ts := envTestTimestamp()

	var versionCreated bool
	var capturedVersion db.CreateEnvironmentVersionParams
	mock := &mockEnvironmentQuerier{
		CreateEnvironmentFn: func(ctx context.Context, arg db.CreateEnvironmentParams) (db.AccountEnvironment, error) {
			return db.AccountEnvironment{ID: envID, CompanyID: companyID, Name: arg.Name, CreatedAt: ts, UpdatedAt: ts}, nil
		},
		GetEnvironmentFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: id, CompanyID: companyID, Name: "Production"}, nil
		},
		CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			versionCreated = true
			capturedVersion = arg
			return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"name":"Production"}`
	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/environments", bytes.NewBufferString(body))
	req.SetPathValue("id", companyIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateEnvironment(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}
	if !versionCreated {
		t.Fatal("expected CreateEnvironmentVersion to be called")
	}
	if capturedVersion.EnvironmentID != envID {
		t.Errorf("expected version EnvironmentID=%v, got %v", envID, capturedVersion.EnvironmentID)
	}
	if capturedVersion.Description.Valid {
		t.Errorf("expected empty description, got %q", capturedVersion.Description.String)
	}
}

func TestEnvironmentCreateProductSnapshotsVersion(t *testing.T) {
	envID := envTestUUID(10)
	productID := envTestUUID(20)
	ts := envTestTimestamp()

	var versionCreated bool
	mock := &mockEnvironmentQuerier{
		CreateProductFn: func(ctx context.Context, arg db.CreateProductParams) (db.EnvironmentProduct, error) {
			return db.EnvironmentProduct{ID: productID, EnvironmentID: envID, ProductName: arg.ProductName, CreatedAt: ts, UpdatedAt: ts}, nil
		},
		GetEnvironmentFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: id, Name: "Production"}, nil
		},
		CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			versionCreated = true
			return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"productName":"Istio","isSoloProduct":true}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/products", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateProduct(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}
	if !versionCreated {
		t.Fatal("expected CreateEnvironmentVersion to be called on product create")
	}
}

func TestEnvironmentCreateClusterSnapshotsVersion(t *testing.T) {
	envID := envTestUUID(10)
	clusterID := envTestUUID(30)
	ts := envTestTimestamp()

	var versionCreated bool
	mock := &mockEnvironmentQuerier{
		CreateClusterFn: func(ctx context.Context, arg db.CreateClusterParams) (db.EnvironmentCluster, error) {
			return db.EnvironmentCluster{ID: clusterID, EnvironmentID: envID, Name: arg.Name, CreatedAt: ts, UpdatedAt: ts}, nil
		},
		GetEnvironmentFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: id, Name: "Production"}, nil
		},
		CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			versionCreated = true
			return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
		},
	}

	server := newEnvTestServer(mock)

	body := `{"name":"cluster-1"}`
	envIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/environments/"+envIDStr+"/clusters", bytes.NewBufferString(body))
	req.SetPathValue("id", envIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateCluster(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}
	if !versionCreated {
		t.Fatal("expected CreateEnvironmentVersion to be called on cluster create")
	}
}

func TestEnvironmentDeleteProductSnapshotsVersionAfterDelete(t *testing.T) {
	envID := envTestUUID(10)
	productID := envTestUUID(20)

	var deleteCalled, versionCreated bool
	var deleteOrder, versionOrder int
	step := 0

	mock := &mockEnvironmentQuerier{
		GetEnvironmentIDForProductFn: func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
			return envID, nil
		},
		DeleteProductFn: func(ctx context.Context, id pgtype.UUID) error {
			deleteCalled = true
			step++
			deleteOrder = step
			return nil
		},
		GetEnvironmentFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: id, Name: "Production"}, nil
		},
		CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			versionCreated = true
			step++
			versionOrder = step
			return db.AccountEnvironmentVersion{VersionNumber: 2}, nil
		},
	}

	server := newEnvTestServer(mock)

	productIDStr := "14000000-0000-0000-0000-000000000000"
	_ = productID // referenced for clarity
	req := httptest.NewRequest(http.MethodDelete, "/api/environment-products/"+productIDStr, nil)
	req.SetPathValue("id", productIDStr)
	req = envAuthContext(req)
	w := httptest.NewRecorder()

	server.handleDeleteProduct(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}
	if !deleteCalled {
		t.Error("expected DeleteProduct to be called")
	}
	if !versionCreated {
		t.Error("expected CreateEnvironmentVersion to be called")
	}
	if deleteOrder == 0 || versionOrder == 0 || deleteOrder > versionOrder {
		t.Errorf("expected snapshot AFTER delete; got delete@%d, version@%d", deleteOrder, versionOrder)
	}
}
