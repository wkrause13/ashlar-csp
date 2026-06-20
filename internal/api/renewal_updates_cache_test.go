package api

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type renewalCacheMockQuerier struct {
	db.Querier

	GetLatestRenewalUpdateByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error)
	SetCompanyCSMRenewalNotesCacheFunc  func(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error
}

func (m *renewalCacheMockQuerier) GetLatestRenewalUpdateByCompany(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error) {
	return m.GetLatestRenewalUpdateByCompanyFunc(ctx, companyID)
}

func (m *renewalCacheMockQuerier) SetCompanyCSMRenewalNotesCache(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error {
	return m.SetCompanyCSMRenewalNotesCacheFunc(ctx, arg)
}

func TestRecomputeCompanyCSMRenewalNotesCache_NoRowsSetsNull(t *testing.T) {
	companyID := test.NewUUID([16]byte{1})

	var got pgtype.Text

	mock := &renewalCacheMockQuerier{
		GetLatestRenewalUpdateByCompanyFunc: func(ctx context.Context, cid pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error) {
			return db.GetLatestRenewalUpdateByCompanyRow{}, pgx.ErrNoRows
		},
		SetCompanyCSMRenewalNotesCacheFunc: func(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error {
			got = arg.CsmRenewalNotes
			return nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))
	if err := s.recomputeCompanyCSMRenewalNotesCache(context.Background(), companyID); err != nil {
		t.Fatalf("recompute err=%v", err)
	}

	if got.Valid {
		t.Fatalf("expected null cache, got %+v", got)
	}
}

func TestRecomputeCompanyCSMRenewalNotesCache_LatestSetsValue(t *testing.T) {
	companyID := test.NewUUID([16]byte{2})

	var got pgtype.Text

	mock := &renewalCacheMockQuerier{
		GetLatestRenewalUpdateByCompanyFunc: func(ctx context.Context, cid pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error) {
			return db.GetLatestRenewalUpdateByCompanyRow{
				Content: test.NewValidText("hello"),
			}, nil
		},
		SetCompanyCSMRenewalNotesCacheFunc: func(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error {
			got = arg.CsmRenewalNotes
			return nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))
	if err := s.recomputeCompanyCSMRenewalNotesCache(context.Background(), companyID); err != nil {
		t.Fatalf("recompute err=%v", err)
	}

	if !got.Valid || got.String != "hello" {
		t.Fatalf("expected cache 'hello', got %+v", got)
	}
}
