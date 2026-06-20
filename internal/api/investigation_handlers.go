package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

// Investigation represents an investigation for the API
type Investigation struct {
	ID                   string  `json:"id"`
	AccountID            string  `json:"accountId"`
	InitiatedBy          *string `json:"initiatedBy"`
	SourceType           *string `json:"sourceType"`
	SourceID             *string `json:"sourceId"`
	Product              string  `json:"product"`
	ProductVersion       *string `json:"productVersion"`
	Description          string  `json:"description"`
	Mode                 string  `json:"mode"`
	Status               string  `json:"status"`
	PlaybookID           *string `json:"playbookId"`
	JobID                *string `json:"jobId"`
	Conclusion           *string `json:"conclusion"`
	Summary              *string `json:"summary"`
	Resolution           *string `json:"resolution"`
	BundleUrl            *string `json:"bundleUrl"`
	EnvironmentExpiresAt *string `json:"environmentExpiresAt"`
	CreatedAt            string  `json:"createdAt"`
	UpdatedAt            string  `json:"updatedAt"`
}

// InvestigationLog represents a single step/log entry in an investigation
type InvestigationLog struct {
	ID              string  `json:"id"`
	InvestigationID string  `json:"investigationId"`
	StepNumber      int32   `json:"stepNumber"`
	Command         string  `json:"command"`
	Output          *string `json:"output"`
	Status          string  `json:"status"`
	ExecutedAt      string  `json:"executedAt"`
}

// toAPIInvestigation converts a db.Investigation to an API Investigation
func toAPIInvestigation(i db.Investigation) Investigation {
	inv := Investigation{
		ID:             uuidToString(i.ID),
		AccountID:      uuidToString(i.AccountID),
		InitiatedBy:    uuidToPtr(i.InitiatedBy),
		SourceType:     textToPtr(i.SourceType),
		SourceID:       textToPtr(i.SourceID),
		Product:        i.Product,
		ProductVersion: textToPtr(i.ProductVersion),
		Description:    i.Description,
		Mode:           i.Mode,
		Status:         i.Status,
		PlaybookID:     textToPtr(i.PlaybookID),
		JobID:          textToPtr(i.JobID),
		Conclusion:     textToPtr(i.Conclusion),
		Summary:        textToPtr(i.Summary),
		Resolution:     textToPtr(i.Resolution),
		BundleUrl:      textToPtr(i.BundleUrl),
	}

	if i.EnvironmentExpiresAt.Valid {
		s := i.EnvironmentExpiresAt.Time.Format(time.RFC3339)
		inv.EnvironmentExpiresAt = &s
	}
	if i.CreatedAt.Valid {
		inv.CreatedAt = i.CreatedAt.Time.Format(time.RFC3339)
	}
	if i.UpdatedAt.Valid {
		inv.UpdatedAt = i.UpdatedAt.Time.Format(time.RFC3339)
	}

	return inv
}

// toAPIInvestigationLog converts a db.InvestigationLog to an API InvestigationLog
func toAPIInvestigationLog(l db.InvestigationLog) InvestigationLog {
	log := InvestigationLog{
		ID:              uuidToString(l.ID),
		InvestigationID: uuidToString(l.InvestigationID),
		StepNumber:      l.StepNumber,
		Command:         l.Command,
		Output:          textToPtr(l.Output),
		Status:          l.Status,
	}

	if l.ExecutedAt.Valid {
		log.ExecutedAt = l.ExecutedAt.Time.Format(time.RFC3339)
	}

	return log
}

// handleListInvestigations returns investigations for a company
//
//	@Summary		List investigations for a company
//	@Description	Returns a paginated list of investigations for the specified company, ordered by creation date descending.
//	@Tags			investigations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company UUID"
//	@Param			limit	query		int		false	"Page size (max 100)"	default(25)
//	@Param			offset	query		int		false	"Page offset"			default(0)
//	@Success		200		{array}		Investigation
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/investigations [get]
func (s *Server) handleListInvestigations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Parse pagination params
	limit := 25
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	investigations, err := s.queries.ListInvestigationsByAccount(ctx, db.ListInvestigationsByAccountParams{
		AccountID: uuid,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list investigations", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list investigations")
		return
	}

	result := make([]Investigation, 0, len(investigations))
	for _, inv := range investigations {
		result = append(result, toAPIInvestigation(inv))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetInvestigation returns a single investigation with its logs
//
//	@Summary		Get investigation
//	@Description	Returns detailed information for a specific investigation including all execution logs.
//	@Tags			investigations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Investigation UUID"
//	@Success		200	{object}	object{investigation=Investigation,logs=[]InvestigationLog}
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid investigation ID"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse	"Investigation not found"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/investigations/{id} [get]
func (s *Server) handleGetInvestigation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid investigation ID")
		return
	}

	investigation, err := s.queries.GetInvestigationByID(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "investigation not found")
			return
		}
		s.logger.Error("failed to get investigation", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to get investigation")
		return
	}

	logs, err := s.queries.ListInvestigationLogs(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to list investigation logs", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list investigation logs")
		return
	}

	apiLogs := make([]InvestigationLog, 0, len(logs))
	for _, l := range logs {
		apiLogs = append(apiLogs, toAPIInvestigationLog(l))
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"investigation": toAPIInvestigation(investigation),
		"logs":          apiLogs,
	})
}
