package versioning

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// EnvQuerier is the subset of db.Querier needed for environment snapshots.
type EnvQuerier interface {
	LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error
	GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
}

// SnapshotEnvironment reads the current state of an environment (plus its
// products and clusters) and inserts a new version row. Must be called inside
// the same transaction as the mutation that produced the new state.
func SnapshotEnvironment(
	ctx context.Context,
	q EnvQuerier,
	envID pgtype.UUID,
	userID pgtype.UUID,
	description string,
) (db.AccountEnvironmentVersion, error) {
	if err := q.LockEnvironmentForSnapshot(ctx, envID); err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("lock environment: %w", err)
	}

	envRow, err := q.GetEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("get environment: %w", err)
	}

	productRows, err := q.ListProductsByEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("list products: %w", err)
	}

	clusters, err := q.ListClustersByEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("list clusters: %w", err)
	}

	// Flatten GetEnvironmentRow / ListProductsByEnvironmentRow back to the bare
	// table types — the snapshot is the table state, not the joined view.
	env := envRowToTable(envRow)
	products := make([]db.EnvironmentProduct, len(productRows))
	for i, p := range productRows {
		products[i] = productRowToTable(p)
	}

	snapBytes, err := BuildEnvironmentSnapshot(env, products, clusters)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("build snapshot: %w", err)
	}

	desc := pgtype.Text{}
	if description != "" {
		desc = pgtype.Text{String: description, Valid: true}
	}

	return q.CreateEnvironmentVersion(ctx, db.CreateEnvironmentVersionParams{
		EnvironmentID:   envID,
		Snapshot:        snapBytes,
		Description:     desc,
		CreatedByUserID: userID,
	})
}

// envRowToTable strips the joined `updated_by_name` column off
// db.GetEnvironmentRow to produce a bare db.AccountEnvironment.
func envRowToTable(r db.GetEnvironmentRow) db.AccountEnvironment {
	return db.AccountEnvironment{
		ID:                 r.ID,
		CompanyID:          r.CompanyID,
		Name:               r.Name,
		CloudProvider:      r.CloudProvider,
		Platform:           r.Platform,
		KubernetesVersion:  r.KubernetesVersion,
		NodeCount:          r.NodeCount,
		MeshSize:           r.MeshSize,
		CallVolumeEstimate: r.CallVolumeEstimate,
		Notes:              r.Notes,
		CreatedAt:          r.CreatedAt,
		UpdatedAt:          r.UpdatedAt,
		UpdatedByUserID:    r.UpdatedByUserID,
		IsProduction:       r.IsProduction,
		OpenshiftVersion:   r.OpenshiftVersion,
		ServiceCount:       r.ServiceCount,
		DeploymentCount:    r.DeploymentCount,
		NamespaceCount:     r.NamespaceCount,
		WorkspaceCount:     r.WorkspaceCount,
	}
}

// productRowToTable strips the joined `updated_by_name` column off
// db.ListProductsByEnvironmentRow to produce a bare db.EnvironmentProduct.
func productRowToTable(r db.ListProductsByEnvironmentRow) db.EnvironmentProduct {
	return db.EnvironmentProduct{
		ID:              r.ID,
		EnvironmentID:   r.EnvironmentID,
		ProductName:     r.ProductName,
		ProductVersion:  r.ProductVersion,
		Distribution:    r.Distribution,
		IsSoloProduct:   r.IsSoloProduct,
		Features:        r.Features,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
		UpdatedByUserID: r.UpdatedByUserID,
		DataplaneMode:   r.DataplaneMode,
		MtlsMode:        r.MtlsMode,
		OutboundPolicy:  r.OutboundPolicy,
		DnsCapture:      r.DnsCapture,
		AmbientEnabled:  r.AmbientEnabled,
		TracingProvider: r.TracingProvider,
		SourceTicketID:  r.SourceTicketID,
	}
}
