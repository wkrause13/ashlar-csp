package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	db "github.com/solo-io/customer360/internal/db"
)

// bulkEmailStaleAfter is how long a campaign can sit in 'sending' without a
// heartbeat (its updated_at being bumped by runCampaign's progress flush)
// before the reconciler treats it as orphaned and resumes it.
const bulkEmailStaleAfter = 2 * time.Minute

// maxBulkEmailResumeAttempts caps how many times the reconciler will re-claim a
// campaign stuck in 'sending' before giving up (marking it terminal). Each claim
// increments resume_attempts; an unrecoverable sender otherwise loops forever.
const maxBulkEmailResumeAttempts = 5

// StartBulkEmailReconciler resumes campaigns orphaned by a crash/restart. It runs
// once at startup and then on a ticker. Multi-replica safe: ClaimStaleSendingCampaign
// is an atomic guard so only one replica resumes a given campaign.
func (s *Server) StartBulkEmailReconciler(ctx context.Context) {
	s.reconcileBulkEmailCampaigns(ctx)
	t := time.NewTicker(bulkEmailStaleAfter)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.reconcileBulkEmailCampaigns(ctx)
		}
	}
}

func (s *Server) reconcileBulkEmailCampaigns(ctx context.Context) {
	threshold := pgtype.Timestamptz{Time: time.Now().Add(-bulkEmailStaleAfter), Valid: true}
	stale, err := s.queries.ListStaleSendingCampaigns(ctx, threshold)
	if err != nil {
		s.logger.Error("reconcile: list stale campaigns failed", "error", err)
		return
	}
	for _, c := range stale {
		claimed, err := s.queries.ClaimStaleSendingCampaign(ctx, db.ClaimStaleSendingCampaignParams{ID: c.ID, UpdatedAt: threshold})
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.logger.Error("reconcile: claim failed", "campaign_id", uuidToString(c.ID), "error", err)
			}
			continue // lost the race or no longer stale
		}
		// Recipients stuck in 'sending' were claimed by the interrupted run and
		// may or may not have been delivered. Fail them (at-most-once delivery)
		// instead of re-sending blindly; an admin retry can re-send deliberately.
		if err := s.queries.FailInFlightBulkEmailRecipients(ctx, db.FailInFlightBulkEmailRecipientsParams{
			CampaignID:   claimed.ID,
			ErrorMessage: pgtype.Text{String: "send interrupted; delivery unconfirmed", Valid: true},
		}); err != nil {
			s.logger.Error("reconcile: failed to fail in-flight recipients", "campaign_id", uuidToString(claimed.ID), "error", err)
		}
		if int(claimed.ResumeAttempts) > maxBulkEmailResumeAttempts {
			s.logger.Warn("reconcile: abandoning campaign after repeated resume failures",
				"campaign_id", uuidToString(claimed.ID), "attempts", claimed.ResumeAttempts)
			// Fail pending recipients FIRST so the terminal flush counts them
			// (and finalizeCampaign refunds their reserved quota).
			if err := s.queries.FailPendingBulkEmailRecipients(ctx, db.FailPendingBulkEmailRecipientsParams{
				CampaignID:   claimed.ID,
				ErrorMessage: pgtype.Text{String: "abandoned after repeated resume failures", Valid: true},
			}); err != nil {
				s.logger.Error("reconcile: failed to fail pending recipients", "campaign_id", uuidToString(claimed.ID), "error", err)
			}
			s.finalizeCampaign(ctx, claimed.ID)
			continue
		}
		sender, senderEmail, err := s.rebuildCampaignSender(ctx, claimed)
		if err != nil {
			s.logger.Warn("reconcile: cannot rebuild sender, leaving for manual retry", "campaign_id", uuidToString(claimed.ID), "error", err)
			continue
		}
		// Sender rebuilt OK, so this campaign is recoverable: reset the attempt
		// counter. The cap therefore tracks CONSECUTIVE rebuild failures (the
		// unrecoverable-sender case), not total resumes, so a campaign that keeps
		// making progress across restarts is never prematurely abandoned.
		if err := s.queries.ResetBulkEmailResumeAttempts(ctx, claimed.ID); err != nil {
			s.logger.Error("reconcile: failed to reset resume attempts", "campaign_id", uuidToString(claimed.ID), "error", err)
		}
		s.logger.Info("reconcile: resuming campaign", "campaign_id", uuidToString(claimed.ID))
		go s.runCampaign(context.Background(), claimed, sender, senderEmail)
	}
}

// rebuildCampaignSender reconstructs the Gmail sender for a campaign without an
// HTTP request, choosing the service-account or the user's integration. All
// errors are *gmailClientError so HTTP callers report a meaningful status
// instead of masking the cause behind the generic fallback.
func (s *Server) rebuildCampaignSender(ctx context.Context, campaign db.BulkEmailCampaign) (emailSender, string, error) {
	if campaign.ServiceAccountID.Valid {
		return s.resolveServiceAccountGmailClient(ctx, campaign.ServiceAccountID, campaign.UserID)
	}
	user, err := s.queries.GetUserByID(ctx, campaign.UserID)
	if err != nil {
		s.logger.Error("failed to look up campaign owner", "campaign_id", uuidToString(campaign.ID), "error", err)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", &gmailClientError{status: http.StatusConflict, message: "Campaign owner user no longer exists"}
		}
		return nil, "", &gmailClientError{status: http.StatusInternalServerError, message: "Failed to look up campaign owner"}
	}
	client, err := s.resolveUserGmailClient(ctx, user.Email)
	return client, user.Email, err
}
