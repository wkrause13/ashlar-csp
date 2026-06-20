package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type companiesBySourceIDsRequest struct {
	Source    string   `json:"source"`
	SourceIDs []string `json:"sourceIds"`
}

type companySourceIDMatch struct {
	SourceID        string  `json:"sourceId"`
	Found           bool    `json:"found"`
	CompanyID       *string `json:"companyId,omitempty"`
	CompanyName     *string `json:"companyName,omitempty"`
	MatchedSourceID *string `json:"matchedSourceId,omitempty"`
	MatchType       string  `json:"matchType"` // exact | prefix | not_found
}

type companiesBySourceIDsResponse struct {
	Source         string                 `json:"source"`
	RequestedCount int                    `json:"requestedCount"`
	FoundCount     int                    `json:"foundCount"`
	Rows           []companySourceIDMatch `json:"rows"`
}

type territoryCustomer360ActivityRequest struct {
	Source          string   `json:"source"`
	OwnerEmail      string   `json:"ownerEmail,omitempty"`
	AccountIDs      []string `json:"accountIds"`
	PerAccountLimit int      `json:"perAccountLimit"`
	MaxAccounts     int      `json:"maxAccounts"`
	SourceTypes     []string `json:"sourceTypes,omitempty"`
}

type territoryCustomer360ActivityItem struct {
	ID         string `json:"id"`
	SourceType string `json:"sourceType"`
	OccurredAt string `json:"occurredAt"`
	Title      string `json:"title,omitempty"`
	Preview    string `json:"preview,omitempty"`
}

type territoryCustomer360ActivityAccount struct {
	SourceID        string                             `json:"sourceId"`
	Found           bool                               `json:"found"`
	CompanyID       *string                            `json:"companyId,omitempty"`
	CompanyName     *string                            `json:"companyName,omitempty"`
	MatchedSourceID *string                            `json:"matchedSourceId,omitempty"`
	MatchType       string                             `json:"matchType"` // exact | prefix | not_found
	Activities      []territoryCustomer360ActivityItem `json:"activities"`
}

type territoryCustomer360ActivityResponse struct {
	Source          string                                `json:"source"`
	RequestedCount  int                                   `json:"requestedCount"`
	ResolvedCount   int                                   `json:"resolvedCount"`
	PerAccountLimit int                                   `json:"perAccountLimit"`
	Rows            []territoryCustomer360ActivityAccount `json:"rows"`
}

func uniqueNonEmpty(values []string, capN int) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		s := strings.TrimSpace(v)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if capN > 0 && len(out) >= capN {
			break
		}
	}
	return out
}

func textToStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func (s *Server) resolveCompanyBySourceIDFlexible(ctx context.Context, source string, sourceID string) (db.Company, string, error) {
	company, err := s.queries.GetCompanyBySourceID(ctx, db.GetCompanyBySourceIDParams{
		Source:   source,
		SourceID: sourceID,
	})
	if err == nil {
		return company, "exact", nil
	}
	if !isNotFoundError(err) {
		return db.Company{}, "", fmt.Errorf("looking up company by source id: %w", err)
	}

	if source == "salesforce" && len(sourceID) >= 15 {
		normalized := sourceID
		if len(sourceID) == 18 {
			normalized = sourceID[:15]
		}
		company, prefixErr := s.queries.GetCompanyBySourceIDPrefix(ctx, db.GetCompanyBySourceIDPrefixParams{
			Source:   source,
			SourceID: normalized,
		})
		if prefixErr == nil {
			return company, "prefix", nil
		}
		if !isNotFoundError(prefixErr) {
			return db.Company{}, "", fmt.Errorf("looking up company by source id prefix: %w", prefixErr)
		}
	}

	return db.Company{}, "not_found", pgx.ErrNoRows
}

func parseAccountIDCandidates(record map[string]interface{}) []string {
	keys := []string{"id", "account_id", "sfdc_id"}
	candidates := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		raw, ok := record[key]
		if !ok || raw == nil {
			continue
		}
		value, ok := raw.(string)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		candidates = append(candidates, trimmed)
		lowered := strings.ToLower(trimmed)
		if lowered != trimmed {
			candidates = append(candidates, lowered)
		}
		normalized := normalizeSalesforceAccountID(trimmed)
		if normalized != "" && normalized != trimmed && normalized != lowered {
			candidates = append(candidates, normalized)
		}
	}
	return candidates
}

func (s *Server) fetchAllowedTerritoryAccountIDs(ctx context.Context, ownerEmail string) (map[string]struct{}, error) {
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		return nil, fmt.Errorf("hivemind proxy not configured")
	}

	accountsURL := s.hivemindWebBaseURL + "/api/accounts?ownerEmail=" + url.QueryEscape(ownerEmail) + "&page=1&rows=2000"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, accountsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("building owner account scope request: %w", err)
	}
	req.Header.Set("x-api-key", s.hivemindAPIKey)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling owner account scope endpoint: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("owner account scope endpoint returned %d: %s", resp.StatusCode, string(body))
	}

	var payload struct {
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decoding owner account scope payload: %w", err)
	}

	allowed := make(map[string]struct{}, len(payload.Records)*3)
	for _, record := range payload.Records {
		for _, candidate := range parseAccountIDCandidates(record) {
			allowed[candidate] = struct{}{}
		}
	}
	return allowed, nil
}

// handleGetCompaniesBySourceIDs resolves many external source IDs (e.g. Salesforce account IDs) to Customer360 companies.
//
//	@Summary		Resolve companies by source IDs (bulk)
//	@Description	Resolves many external source IDs (e.g. Salesforce account IDs) to Customer360 companies in one call. For salesforce, supports both 18-char canonical and 15-char prefix matches. Returns one row per requested source id with the match type (exact, prefix, not_found).
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		companiesBySourceIDsRequest		true	"Source name (default 'salesforce') and array of source ids (max 500)"
//	@Success		200		{object}	companiesBySourceIDsResponse	"Per-id match rows with company id/name and match type"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid request body or sourceIds missing/empty"
//	@Failure		405		{object}	docs.ErrorResponse				"Method not allowed"
//	@Failure		500		{object}	docs.ErrorResponse				"Failed to resolve companies"
//	@Router			/companies/by-source-ids [post]
func (s *Server) handleGetCompaniesBySourceIDs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	var req companiesBySourceIDsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "salesforce"
	}
	sourceIDs := uniqueNonEmpty(req.SourceIDs, 500)
	if len(sourceIDs) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "sourceIds is required (non-empty array)")
		return
	}

	caller := inferCallerApp(r)
	rows := make([]companySourceIDMatch, 0, len(sourceIDs))
	foundCount := 0
	for _, sourceID := range sourceIDs {
		if source == "salesforce" && len(sourceID) != 18 {
			s.logger.Warn("non-canonical salesforce source_id in bulk resolver",
				"source_id", sourceID,
				"source_id_len", len(sourceID),
				"caller", caller,
			)
		}
		company, matchType, err := s.resolveCompanyBySourceIDFlexible(ctx, source, sourceID)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.logger.Error("bulk company source id resolution failed",
					"source", source,
					"source_id", sourceID,
					"caller", caller,
					"error", err,
				)
				s.errorResponse(w, http.StatusInternalServerError, "failed to resolve companies")
				return
			}
			rows = append(rows, companySourceIDMatch{
				SourceID:  sourceID,
				Found:     false,
				MatchType: "not_found",
			})
			continue
		}
		foundCount++
		rows = append(rows, companySourceIDMatch{
			SourceID:        sourceID,
			Found:           true,
			CompanyID:       uuidToStringPtr(company.ID),
			CompanyName:     textToStringPtr(company.Name),
			MatchedSourceID: &company.SourceID,
			MatchType:       matchType,
		})
	}

	s.jsonResponse(w, http.StatusOK, companiesBySourceIDsResponse{
		Source:         source,
		RequestedCount: len(sourceIDs),
		FoundCount:     foundCount,
		Rows:           rows,
	})
}

// handleTerritoryCustomer360Activity returns recent Customer360 activities per account (resolved by source IDs) for blending with hivemind in Territory.
//
//	@Summary		Get recent Customer360 activity per account (territory)
//	@Description	Resolves the supplied account source IDs to Customer360 companies and returns recent activities per account (Gmail, Calendar, Zendesk comments, activity logs by default; Gong is served by hivemind). Non-admins are restricted to accounts in their territory.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		territoryCustomer360ActivityRequest		true	"Source (default 'salesforce'), accountIds, perAccountLimit (1-10, default 3), maxAccounts (1-200, default 80), optional sourceTypes and ownerEmail"
//	@Success		200		{object}	territoryCustomer360ActivityResponse	"Per-account match rows with recent activities"
//	@Failure		400		{object}	docs.ErrorResponse						"Invalid request body or accountIds missing/empty"
//	@Failure		401		{object}	docs.ErrorResponse						"Authentication required"
//	@Failure		403		{object}	docs.ErrorResponse						"Impersonation requires admin access or accounts outside territory"
//	@Failure		405		{object}	docs.ErrorResponse						"Method not allowed"
//	@Failure		500		{object}	docs.ErrorResponse						"Failed to resolve account activity"
//	@Failure		503		{object}	docs.ErrorResponse						"Owner account scope validation unavailable"
//	@Router			/account360/territory-customer360-activity [post]
func (s *Server) handleTerritoryCustomer360Activity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req territoryCustomer360ActivityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, req.OwnerEmail, "")
	if ownerErr != nil {
		s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "salesforce"
	}
	maxAccounts := req.MaxAccounts
	if maxAccounts <= 0 {
		maxAccounts = 80
	}
	if maxAccounts > 200 {
		maxAccounts = 200
	}
	perAccountLimit := req.PerAccountLimit
	if perAccountLimit <= 0 {
		perAccountLimit = 3
	}
	if perAccountLimit > 10 {
		perAccountLimit = 10
	}
	// Default to operational Customer360 signals for Account360 territory:
	// Gmail + Calendar + Zendesk + activity logs. Gong is handled in hivemind_web.
	if len(req.SourceTypes) == 0 {
		req.SourceTypes = []string{"gmail_email", "calendar_event", "zendesk_comment", "activity_log"}
	}

	accountIDs := uniqueNonEmpty(req.AccountIDs, maxAccounts)
	if len(accountIDs) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "accountIds is required (non-empty array)")
		return
	}
	if !user.IsAdmin() {
		allowedAccountIDs, allowedErr := s.fetchAllowedTerritoryAccountIDs(ctx, ownerEmail)
		if allowedErr != nil {
			s.logger.Warn("territory-customer360-activity: owner scope lookup failed", "owner_email", ownerEmail, "error", allowedErr)
			s.errorResponse(w, http.StatusServiceUnavailable, "owner account scope validation unavailable")
			return
		}
		for _, accountID := range accountIDs {
			trimmed := strings.TrimSpace(accountID)
			if _, ok := allowedAccountIDs[trimmed]; ok {
				continue
			}
			lowered := strings.ToLower(trimmed)
			if _, ok := allowedAccountIDs[lowered]; ok {
				continue
			}
			normalized := normalizeSalesforceAccountID(trimmed)
			if normalized != "" {
				if _, ok := allowedAccountIDs[normalized]; ok {
					continue
				}
			}
			s.errorResponse(w, http.StatusForbidden, "requested accounts outside your territory")
			return
		}
	}

	rows := make([]territoryCustomer360ActivityAccount, 0, len(accountIDs))
	resolvedCount := 0
	for _, accountID := range accountIDs {
		company, matchType, err := s.resolveCompanyBySourceIDFlexible(ctx, source, accountID)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.logger.Error("territory-customer360-activity: company lookup failed",
					"source", source,
					"account_id", accountID,
					"error", err,
				)
				s.errorResponse(w, http.StatusInternalServerError, "failed to resolve account activity")
				return
			}
			rows = append(rows, territoryCustomer360ActivityAccount{
				SourceID:   accountID,
				Found:      false,
				MatchType:  "not_found",
				Activities: []territoryCustomer360ActivityItem{},
			})
			continue
		}

		resolvedCount++
		fetchLimit := perAccountLimit * 4
		if fetchLimit < 10 {
			fetchLimit = 10
		}
		if fetchLimit > 50 {
			fetchLimit = 50
		}
		acts, actErr := s.queries.GetRecentActivityByCompany(ctx, db.GetRecentActivityByCompanyParams{
			CompanyID: company.ID,
			Column2:   req.SourceTypes,
			Limit:     int32(fetchLimit),
		})
		if actErr != nil {
			s.logger.Warn("territory-customer360-activity: recent activity query failed", "company_id", uuidToString(company.ID), "error", actErr)
			acts = nil
		}

		activityRows := make([]territoryCustomer360ActivityItem, 0, perAccountLimit)
		now := time.Now().UTC()
		for _, a := range acts {
			// Ignore future-dated events in territory signal stream.
			if a.OccurredAt.Valid && a.OccurredAt.Time.After(now) {
				continue
			}
			item := territoryCustomer360ActivityItem{
				ID:         uuidToString(a.ID),
				SourceType: a.SourceType,
				OccurredAt: "",
			}
			if a.OccurredAt.Valid {
				item.OccurredAt = a.OccurredAt.Time.UTC().Format(time.RFC3339)
			}
			if a.Title.Valid {
				item.Title = a.Title.String
			}
			if a.Preview.Valid {
				item.Preview = a.Preview.String
			}
			activityRows = append(activityRows, item)
			if len(activityRows) >= perAccountLimit {
				break
			}
		}

		rows = append(rows, territoryCustomer360ActivityAccount{
			SourceID:        accountID,
			Found:           true,
			CompanyID:       uuidToStringPtr(company.ID),
			CompanyName:     textToStringPtr(company.Name),
			MatchedSourceID: &company.SourceID,
			MatchType:       matchType,
			Activities:      activityRows,
		})
	}

	s.jsonResponse(w, http.StatusOK, territoryCustomer360ActivityResponse{
		Source:          source,
		RequestedCount:  len(accountIDs),
		ResolvedCount:   resolvedCount,
		PerAccountLimit: perAccountLimit,
		Rows:            rows,
	})
}
