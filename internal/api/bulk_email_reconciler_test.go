package api

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	db "github.com/solo-io/customer360/internal/db"
)

type reconcilerQuerier struct {
	db.Querier
	stale   []db.BulkEmailCampaign
	claimOK map[[16]byte]bool // which campaign IDs this replica "wins" the claim for
	claimed [][16]byte

	getUserByIDCalled         bool
	checkSAAccessCalled       bool
	checkUserServiceAccountFn func(ctx context.Context, arg db.CheckUserServiceAccountAccessParams) (bool, error)

	failPendingCalledFor  [][16]byte // campaign IDs passed to FailPendingBulkEmailRecipients
	failInFlightCalledFor [][16]byte // campaign IDs passed to FailInFlightBulkEmailRecipients
	updateCountsStatus    string     // last status passed to UpdateBulkEmailCampaignCounts
	finalizeStatus        string     // last status passed to FinalizeBulkEmailCampaign
	recipientCounts       db.CountBulkEmailRecipientStatusesRow
	refunded              int32
	refundCalled          bool
}

func (q *reconcilerQuerier) ListStaleSendingCampaigns(ctx context.Context, updatedAt pgtype.Timestamptz) ([]db.BulkEmailCampaign, error) {
	return q.stale, nil
}
func (q *reconcilerQuerier) ClaimStaleSendingCampaign(ctx context.Context, arg db.ClaimStaleSendingCampaignParams) (db.BulkEmailCampaign, error) {
	if q.claimOK[arg.ID.Bytes] {
		q.claimed = append(q.claimed, arg.ID.Bytes)
		for _, c := range q.stale {
			if c.ID.Bytes == arg.ID.Bytes {
				return c, nil
			}
		}
	}
	return db.BulkEmailCampaign{}, pgx.ErrNoRows
}

// GetUserByID returns an error so rebuildCampaignSender fails and no real
// runCampaign goroutine is spawned during the test. It also records that the
// user-integration branch was taken.
func (q *reconcilerQuerier) GetUserByID(ctx context.Context, id pgtype.UUID) (db.User, error) {
	q.getUserByIDCalled = true
	return db.User{}, pgx.ErrNoRows
}

// CheckUserServiceAccountAccess records that the service-account branch was
// taken and (by default) fails fast so no real Gmail client is built.
func (q *reconcilerQuerier) CheckUserServiceAccountAccess(ctx context.Context, arg db.CheckUserServiceAccountAccessParams) (bool, error) {
	q.checkSAAccessCalled = true
	if q.checkUserServiceAccountFn != nil {
		return q.checkUserServiceAccountFn(ctx, arg)
	}
	return false, pgx.ErrNoRows
}

// FailPendingBulkEmailRecipients records the campaign whose pending recipients
// were marked failed during the give-up path.
func (q *reconcilerQuerier) FailPendingBulkEmailRecipients(ctx context.Context, arg db.FailPendingBulkEmailRecipientsParams) error {
	q.failPendingCalledFor = append(q.failPendingCalledFor, arg.CampaignID.Bytes)
	return nil
}

// FailInFlightBulkEmailRecipients records the campaign whose interrupted
// in-flight ('sending') recipients were failed after a claim.
func (q *reconcilerQuerier) FailInFlightBulkEmailRecipients(ctx context.Context, arg db.FailInFlightBulkEmailRecipientsParams) error {
	q.failInFlightCalledFor = append(q.failInFlightCalledFor, arg.CampaignID.Bytes)
	return nil
}

// CountBulkEmailRecipientStatuses returns the configured counts (zero row by
// default), standing in for the post-FailPending recipient state.
func (q *reconcilerQuerier) CountBulkEmailRecipientStatuses(ctx context.Context, campaignID pgtype.UUID) (db.CountBulkEmailRecipientStatusesRow, error) {
	return q.recipientCounts, nil
}

// UpdateBulkEmailCampaignCounts records the status flushCampaignProgress writes.
func (q *reconcilerQuerier) UpdateBulkEmailCampaignCounts(ctx context.Context, arg db.UpdateBulkEmailCampaignCountsParams) error {
	q.updateCountsStatus = arg.Status
	return nil
}

// FinalizeBulkEmailCampaign records the terminal transition.
func (q *reconcilerQuerier) FinalizeBulkEmailCampaign(ctx context.Context, arg db.FinalizeBulkEmailCampaignParams) (pgtype.UUID, error) {
	q.finalizeStatus = arg.Status
	return arg.ID, nil
}

func (q *reconcilerQuerier) RefundBulkEmailQuota(ctx context.Context, n int32) error {
	q.refunded = n
	q.refundCalled = true
	return nil
}

func TestReconcile_OnlyResumesClaimed(t *testing.T) {
	idA := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	idB := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	q := &reconcilerQuerier{
		stale:   []db.BulkEmailCampaign{{ID: idA}, {ID: idB}},
		claimOK: map[[16]byte]bool{idA.Bytes: true}, // lose B's race
	}
	s := &Server{queries: q, logger: slog.Default()}

	s.reconcileBulkEmailCampaigns(context.Background())

	if len(q.claimed) != 1 || q.claimed[0] != idA.Bytes {
		t.Fatalf("claimed = %v, want [A only]", q.claimed)
	}
}

// TestReconcile_GivesUpAfterMaxAttempts verifies that once a campaign's
// resume_attempts exceeds the cap, the reconciler abandons it: it fails the
// pending recipients, marks the campaign terminal ("partial"), and does NOT
// attempt to rebuild the sender / resume sending.
func TestReconcile_GivesUpAfterMaxAttempts(t *testing.T) {
	idA := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	q := &reconcilerQuerier{
		stale:   []db.BulkEmailCampaign{{ID: idA, ResumeAttempts: maxBulkEmailResumeAttempts + 1}},
		claimOK: map[[16]byte]bool{idA.Bytes: true},
		// Recipient state after FailPending: the 4 never-sent recipients are failed.
		recipientCounts: db.CountBulkEmailRecipientStatusesRow{Sent: 6, Failed: 4},
	}
	s := &Server{queries: q, logger: slog.Default()}

	s.reconcileBulkEmailCampaigns(context.Background())

	if len(q.failPendingCalledFor) != 1 || q.failPendingCalledFor[0] != idA.Bytes {
		t.Fatalf("FailPendingBulkEmailRecipients called for %v, want [A]", q.failPendingCalledFor)
	}
	if q.finalizeStatus != "partial" {
		t.Errorf("finalized campaign status = %q, want %q", q.finalizeStatus, "partial")
	}
	// Quota was reserved for the abandoned (now failed) recipients; abandoning
	// the campaign must give that quota back.
	if !q.refundCalled || q.refunded != 4 {
		t.Errorf("refund called=%v refunded=%d, want refund of the 4 failed sends", q.refundCalled, q.refunded)
	}
	if q.getUserByIDCalled || q.checkSAAccessCalled {
		t.Error("rebuild path should NOT be taken for an abandoned campaign")
	}
}

// A claimed campaign may have recipients stuck in 'sending' from the
// interrupted run; they may or may not have been delivered. The reconciler
// must fail them (at-most-once delivery) rather than leave them in limbo.
func TestReconcile_FailsInFlightRecipientsOnClaim(t *testing.T) {
	idA := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	q := &reconcilerQuerier{
		stale:   []db.BulkEmailCampaign{{ID: idA}},
		claimOK: map[[16]byte]bool{idA.Bytes: true},
	}
	s := &Server{queries: q, logger: slog.Default()}

	s.reconcileBulkEmailCampaigns(context.Background())

	if len(q.failInFlightCalledFor) != 1 || q.failInFlightCalledFor[0] != idA.Bytes {
		t.Fatalf("FailInFlightBulkEmailRecipients called for %v, want [A]", q.failInFlightCalledFor)
	}
}

// rebuildCampaignSender must wrap user-lookup failures in *gmailClientError so
// the retry handler reports a meaningful status instead of masking a DB error
// behind the generic 500 fallback.
func TestRebuildCampaignSender_WrapsUserLookupError(t *testing.T) {
	q := &reconcilerQuerier{} // GetUserByID fails with pgx.ErrNoRows
	s := &Server{queries: q, logger: slog.Default()}

	_, _, err := s.rebuildCampaignSender(context.Background(), db.BulkEmailCampaign{UserID: pgtype.UUID{Bytes: [16]byte{9}, Valid: true}})
	if err == nil {
		t.Fatal("expected error from missing campaign owner")
	}
	var ge *gmailClientError
	if !errors.As(err, &ge) {
		t.Fatalf("error %v (%T) should be a *gmailClientError carrying an HTTP status", err, err)
	}
}

// TestReconcile_ResumesAtThreshold pins the give-up boundary: a campaign claimed
// with resume_attempts == maxBulkEmailResumeAttempts (exactly 5) is NOT abandoned.
// The give-up branch fires only when attempts EXCEED the cap (> 5), so at the
// threshold the reconciler must instead attempt to rebuild the sender. We assert
// the abandon side effects never happen and that the rebuild path was reached
// (GetUserByID is called, since the fixture has no ServiceAccountID and the mock
// then fails the rebuild). This test FAILS if the check were `>=` instead of `>`.
func TestReconcile_ResumesAtThreshold(t *testing.T) {
	idA := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	q := &reconcilerQuerier{
		stale:   []db.BulkEmailCampaign{{ID: idA, ResumeAttempts: maxBulkEmailResumeAttempts}},
		claimOK: map[[16]byte]bool{idA.Bytes: true},
	}
	s := &Server{queries: q, logger: slog.Default()}

	s.reconcileBulkEmailCampaigns(context.Background())

	if len(q.failPendingCalledFor) != 0 {
		t.Errorf("FailPendingBulkEmailRecipients called for %v, want none at the threshold", q.failPendingCalledFor)
	}
	if q.updateCountsStatus == "partial" || q.finalizeStatus == "partial" {
		t.Errorf("campaign status = %q/%q, want it NOT abandoned at the threshold", q.updateCountsStatus, q.finalizeStatus)
	}
	if !q.getUserByIDCalled {
		t.Error("expected rebuild path to be reached at the threshold (GetUserByID), but it was not")
	}
}

// TestRebuildCampaignSender_BranchSelection verifies that rebuildCampaignSender
// chooses the service-account path when campaign.ServiceAccountID.Valid is true
// (so retries send from the campaign's original address), and the user-integration
// path otherwise. We assert on which querier method is invoked rather than on a
// fully-built Gmail client: the SA branch fails fast in CheckUserServiceAccountAccess
// and the user branch fails fast in GetUserByID, so neither needs real OAuth.
func TestRebuildCampaignSender_BranchSelection(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}
	saID := pgtype.UUID{Bytes: [16]byte{7}, Valid: true}

	t.Run("service account campaign uses SA branch", func(t *testing.T) {
		q := &reconcilerQuerier{}
		s := &Server{queries: q, logger: slog.Default()}

		campaign := db.BulkEmailCampaign{UserID: userID, ServiceAccountID: saID}
		_, _, err := s.rebuildCampaignSender(context.Background(), campaign)
		if err == nil {
			t.Fatal("expected error from fail-fast SA access check")
		}
		if !q.checkSAAccessCalled {
			t.Error("expected service-account branch (CheckUserServiceAccountAccess) to be taken")
		}
		if q.getUserByIDCalled {
			t.Error("GetUserByID should NOT be called for a campaign with a valid ServiceAccountID")
		}
	})

	t.Run("user campaign uses user-integration branch", func(t *testing.T) {
		q := &reconcilerQuerier{}
		s := &Server{queries: q, logger: slog.Default()}

		campaign := db.BulkEmailCampaign{UserID: userID} // ServiceAccountID zero/invalid
		_, _, err := s.rebuildCampaignSender(context.Background(), campaign)
		if err == nil {
			t.Fatal("expected error from fail-fast GetUserByID")
		}
		if !q.getUserByIDCalled {
			t.Error("expected user-integration branch (GetUserByID) to be taken")
		}
		if q.checkSAAccessCalled {
			t.Error("CheckUserServiceAccountAccess should NOT be called for a campaign without a ServiceAccountID")
		}
	})
}
