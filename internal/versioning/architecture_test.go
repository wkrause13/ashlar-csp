package versioning

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockArchQuerier struct {
	db.Querier
	createVersionFn func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error)
	lockFn          func(ctx context.Context, id pgtype.UUID) error
}

func (m *mockArchQuerier) CreateArchitectureDocVersion(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
	return m.createVersionFn(ctx, arg)
}

func (m *mockArchQuerier) LockArchitectureDocForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.lockFn != nil {
		return m.lockFn(ctx, id)
	}
	return nil
}

func TestSnapshotArchitectureDoc(t *testing.T) {
	docID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateArchitectureDocVersionParams
	mock := &mockArchQuerier{
		createVersionFn: func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
			captured = arg
			return db.ArchitectureDocVersion{ID: pgtype.UUID{Bytes: [16]byte{99}, Valid: true}, VersionNumber: 3}, nil
		},
	}

	_, err := SnapshotArchitectureDoc(context.Background(), mock, docID, "new content", userID, "Reverted to v2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if captured.ArchitectureDocID != docID {
		t.Errorf("docID not passed through")
	}
	if captured.Content != "new content" {
		t.Errorf("content mismatch: got %q", captured.Content)
	}
	if captured.CreatedByUserID != userID {
		t.Errorf("userID not passed through")
	}
	if !captured.Description.Valid || captured.Description.String != "Reverted to v2" {
		t.Errorf("description mismatch: %+v", captured.Description)
	}
}

func TestSnapshotArchitectureDoc_EmptyDescription(t *testing.T) {
	docID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateArchitectureDocVersionParams
	mock := &mockArchQuerier{
		createVersionFn: func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
			captured = arg
			return db.ArchitectureDocVersion{}, nil
		},
	}

	_, err := SnapshotArchitectureDoc(context.Background(), mock, docID, "content", userID, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if captured.Description.Valid {
		t.Errorf("expected NULL description, got valid: %q", captured.Description.String)
	}
}
