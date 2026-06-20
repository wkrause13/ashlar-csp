package versioning

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestBuildEnvironmentSnapshot(t *testing.T) {
	envID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	ts := pgtype.Timestamptz{Time: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), Valid: true}

	env := db.AccountEnvironment{
		ID:        envID,
		Name:      "prod-us",
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	products := []db.EnvironmentProduct{
		{ID: pgtype.UUID{Bytes: [16]byte{10}, Valid: true}, EnvironmentID: envID, ProductName: "gloo-mesh"},
	}
	clusters := []db.EnvironmentCluster{
		{ID: pgtype.UUID{Bytes: [16]byte{20}, Valid: true}, EnvironmentID: envID, Name: "cluster-1"},
	}

	snap, err := BuildEnvironmentSnapshot(env, products, clusters)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed EnvironmentSnapshot
	if err := json.Unmarshal(snap, &parsed); err != nil {
		t.Fatalf("snapshot not valid JSON: %v", err)
	}

	if parsed.Environment.Name != "prod-us" {
		t.Errorf("env name not captured: %q", parsed.Environment.Name)
	}
	if len(parsed.Products) != 1 || parsed.Products[0].ProductName != "gloo-mesh" {
		t.Errorf("products not captured: %+v", parsed.Products)
	}
	if len(parsed.Clusters) != 1 || parsed.Clusters[0].Name != "cluster-1" {
		t.Errorf("clusters not captured: %+v", parsed.Clusters)
	}
}
