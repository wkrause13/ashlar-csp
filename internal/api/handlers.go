package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/pgutil"
)

// swagger type reference
var _ = docs.ErrorResponse{}

// handleHealth returns API health status
//
//	@Summary		Health check
//	@Description	Returns API health status and current timestamp
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	docs.HealthResponse
//	@Router			/health [get]
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, http.StatusOK, map[string]string{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// ObjectSummary represents an object with field counts
type ObjectSummary struct {
	Name            string           `json:"name"`
	FieldCount      int              `json:"fieldCount"`
	DirectionCounts map[string]int64 `json:"directionCounts"`
}

// handleListObjects lists all Salesforce objects with field mappings
//
//	@Summary		List objects
//	@Description	Returns all Salesforce objects that have field mappings configured (legacy endpoint)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		ObjectSummary
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/objects [get]
func (s *Server) handleListObjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	objects, err := s.queries.ListObjectsWithMappings(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to list objects")
		return
	}

	summaries := make([]ObjectSummary, 0, len(objects))
	for _, obj := range objects {
		counts, err := s.queries.CountFieldsByDirection(ctx, obj)
		if err != nil {
			continue
		}

		dirCounts := make(map[string]int64)
		total := 0
		for _, c := range counts {
			dirCounts[c.Direction] = c.Count
			total += int(c.Count)
		}

		summaries = append(summaries, ObjectSummary{
			Name:            obj,
			FieldCount:      total,
			DirectionCounts: dirCounts,
		})
	}

	s.jsonResponse(w, http.StatusOK, summaries)
}

// DirectionRequest represents a request to update direction
type DirectionRequest struct {
	Direction string `json:"direction"`
}

// DescriptionRequest represents a request to update description
type DescriptionRequest struct {
	Description string `json:"description"`
}

func isValidDirection(dir string) bool {
	switch dir {
	case "receive", "send", "bidirectional", "none":
		return true
	}
	return false
}

// Thin wrappers around pgutil functions for backward compatibility within the api package.
// See internal/pgutil/converters.go for the shared implementations.

func uuidToString(u pgtype.UUID) string             { return pgutil.UUIDToString(u) }
func stringPtr(s string) *string                    { return &s }
func textToPtr(t pgtype.Text) *string               { return pgutil.TextToPtr(t) }
func ptrToText(s *string) pgtype.Text               { return pgutil.ToText(s) }
func boolPgtypeToPtr(b pgtype.Bool) *bool           { return pgutil.BoolToPtr(b) }
func uuidToPtr(u pgtype.UUID) *string               { return pgutil.UUIDToPtr(u) }
func uuidToStringPtr(u pgtype.UUID) *string         { return pgutil.UUIDToPtr(u) }
func dateToStringPtr(d pgtype.Date) *string         { return pgutil.DateToStringPtr(d) }
func timestampToPtr(t pgtype.Timestamptz) *string   { return pgutil.TimestampToPtr(t) }
func int4ToPtr(i pgtype.Int4) *int                  { return pgutil.Int4ToPtr(i) }
func int4ToInt32Ptr(i pgtype.Int4) *int32           { return pgutil.Int4ToInt32Ptr(i) }
func numericToFloat64Ptr(n pgtype.Numeric) *float64 { return pgutil.NumericToFloat64Ptr(n) }
func boolToPtr(b pgtype.Bool) *bool                 { return pgutil.BoolToPtr(b) }
func ptrToBool(b *bool) pgtype.Bool                 { return pgutil.ToBool(b) }
func strToText(s string) pgtype.Text                { return pgutil.ToText(&s) }
