package versioning

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockEnvQuerier struct {
	db.Querier
	getEnvFn        func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	listProductsFn  func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	listClustersFn  func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	createVersionFn func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
	lockFn          func(ctx context.Context, id pgtype.UUID) error
}

func (m *mockEnvQuerier) GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
	return m.getEnvFn(ctx, id)
}
func (m *mockEnvQuerier) ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	return m.listProductsFn(ctx, envID)
}
func (m *mockEnvQuerier) ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	return m.listClustersFn(ctx, envID)
}
func (m *mockEnvQuerier) CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
	return m.createVersionFn(ctx, arg)
}
func (m *mockEnvQuerier) LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.lockFn != nil {
		return m.lockFn(ctx, id)
	}
	return nil
}

func TestSnapshotEnvironment(t *testing.T) {
	envID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateEnvironmentVersionParams
	mock := &mockEnvQuerier{
		getEnvFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: envID, Name: "prod-us"}, nil
		},
		listProductsFn: func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
			return []db.ListProductsByEnvironmentRow{
				{ID: pgtype.UUID{Bytes: [16]byte{10}, Valid: true}, EnvironmentID: envID, ProductName: "gloo-mesh"},
			}, nil
		},
		listClustersFn: func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
			return []db.EnvironmentCluster{
				{ID: pgtype.UUID{Bytes: [16]byte{20}, Valid: true}, EnvironmentID: envID, Name: "cluster-1"},
			}, nil
		},
		createVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			captured = arg
			return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
		},
	}

	_, err := SnapshotEnvironment(context.Background(), mock, envID, userID, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var snap EnvironmentSnapshot
	if err := json.Unmarshal(captured.Snapshot, &snap); err != nil {
		t.Fatalf("snapshot not valid JSON: %v", err)
	}
	if snap.Environment.Name != "prod-us" {
		t.Errorf("env name not captured")
	}
	if len(snap.Products) != 1 || snap.Products[0].ProductName != "gloo-mesh" {
		t.Errorf("products not captured")
	}
	if len(snap.Clusters) != 1 || snap.Clusters[0].Name != "cluster-1" {
		t.Errorf("clusters not captured")
	}
	if captured.EnvironmentID != envID {
		t.Errorf("envID not passed through")
	}
	if captured.CreatedByUserID != userID {
		t.Errorf("userID not passed through")
	}
}

// TestEnvRowToTableFieldCount guards against silent column drop in
// envRowToTable. The joined row should have exactly one more field
// (UpdatedByName) than the bare table type. If sqlc regenerates either
// struct with new columns, this test fails — prompting the maintainer
// to update envRowToTable.
func TestEnvRowToTableFieldCount(t *testing.T) {
	rowFields := reflect.TypeFor[db.GetEnvironmentRow]().NumField()
	tableFields := reflect.TypeFor[db.AccountEnvironment]().NumField()
	if rowFields != tableFields+1 {
		t.Fatalf("db.GetEnvironmentRow (%d fields) should have exactly one more field than db.AccountEnvironment (%d fields). "+
			"If a column was added, update envRowToTable in environment.go.", rowFields, tableFields)
	}
}

// TestProductRowToTableFieldCount guards productRowToTable the same way.
func TestProductRowToTableFieldCount(t *testing.T) {
	rowFields := reflect.TypeFor[db.ListProductsByEnvironmentRow]().NumField()
	tableFields := reflect.TypeFor[db.EnvironmentProduct]().NumField()
	if rowFields != tableFields+1 {
		t.Fatalf("db.ListProductsByEnvironmentRow (%d fields) should have exactly one more field than db.EnvironmentProduct (%d fields). "+
			"If a column was added, update productRowToTable in environment.go.", rowFields, tableFields)
	}
}
