package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

const renewalUpdateSystemType = "renewal_update"

func isRenewalUpdateCustomFieldValues(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}

	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}

	v, ok := m["system_type"].(string)
	return ok && v == renewalUpdateSystemType
}

func (s *Server) recomputeCompanyCSMRenewalNotesCache(ctx context.Context, companyID pgtype.UUID) error {
	latest, err := s.queries.GetLatestRenewalUpdateByCompany(ctx, companyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.queries.SetCompanyCSMRenewalNotesCache(ctx, db.SetCompanyCSMRenewalNotesCacheParams{
				ID:                       companyID,
				CsmRenewalNotes:          pgtype.Text{Valid: false},
				CsmRenewalNotesUpdatedAt: pgtype.Timestamptz{Valid: false},
			})
		}
		return fmt.Errorf("get latest renewal update by company: %w", err)
	}

	return s.queries.SetCompanyCSMRenewalNotesCache(ctx, db.SetCompanyCSMRenewalNotesCacheParams{
		ID:                       companyID,
		CsmRenewalNotes:          latest.Content,
		CsmRenewalNotesUpdatedAt: latest.ActivityDate,
	})
}
