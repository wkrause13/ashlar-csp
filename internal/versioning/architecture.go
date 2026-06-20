// Package versioning provides per-entity snapshotting and revert support
// for architecture documents and account environments.
package versioning

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// ArchQuerier is the subset of db.Querier needed for architecture doc snapshots.
type ArchQuerier interface {
	LockArchitectureDocForSnapshot(ctx context.Context, id pgtype.UUID) error
	CreateArchitectureDocVersion(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error)
}

// SnapshotArchitectureDoc inserts a new version row for the given doc with the
// supplied content. The caller is responsible for running this inside the same
// transaction as the corresponding UPDATE of architecture_docs.content so that
// the live state and version history stay consistent.
func SnapshotArchitectureDoc(
	ctx context.Context,
	q ArchQuerier,
	docID pgtype.UUID,
	content string,
	userID pgtype.UUID,
	description string,
) (db.ArchitectureDocVersion, error) {
	if err := q.LockArchitectureDocForSnapshot(ctx, docID); err != nil {
		return db.ArchitectureDocVersion{}, err
	}

	desc := pgtype.Text{}
	if description != "" {
		desc = pgtype.Text{String: description, Valid: true}
	}

	return q.CreateArchitectureDocVersion(ctx, db.CreateArchitectureDocVersionParams{
		ArchitectureDocID: docID,
		Content:           content,
		Description:       desc,
		CreatedByUserID:   userID,
	})
}
