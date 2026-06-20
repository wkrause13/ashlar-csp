package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/solo-io/customer360/internal/audit"
)

// SyncCursor represents a sync cursor for the API
type SyncCursor struct {
	ObjectName         string  `json:"objectName"`
	LastModifiedCursor string  `json:"lastModifiedCursor"`
	LastSyncAt         *string `json:"lastSyncAt"`
	RecordsSynced      int64   `json:"recordsSynced"`
	Status             string  `json:"status"`
	ErrorMessage       *string `json:"errorMessage"`
}

// SyncStatus represents overall sync status
type SyncStatus struct {
	Cursors      []SyncCursor     `json:"cursors"`
	RecordCounts map[string]int64 `json:"recordCounts"`
}

// handleSyncStatus returns the overall synchronization status
//
//	@Summary		Get sync status
//	@Description	Returns the overall synchronization status including all sync cursors and record counts for each data source
//	@Tags			sync
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	SyncStatus
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/sync/status [get]
func (s *Server) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	cursors, err := s.getCursors(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get sync status")
		return
	}

	counts, err := s.getRecordCounts(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get record counts")
		return
	}

	s.jsonResponse(w, http.StatusOK, SyncStatus{
		Cursors:      cursors,
		RecordCounts: counts,
	})
}

// handleListCursors lists all sync cursors (admin only)
//
//	@Summary		List sync cursors
//	@Description	Returns a list of all sync cursors showing the synchronization state for each data source. Admin access required.
//	@Tags			sync
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		SyncCursor
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/sync/cursors [get]
func (s *Server) handleListCursors(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	cursors, err := s.getCursors(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get cursors")
		return
	}

	s.jsonResponse(w, http.StatusOK, cursors)
}

// handleResetCursor resets a sync cursor for a specific object (admin only)
//
//	@Summary		Reset sync cursor
//	@Description	Resets the sync cursor for a specific object, causing the next sync to start from the beginning. Admin access required.
//	@Tags			sync
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object	path		string	true	"Object name to reset (e.g., salesforce_accounts, zendesk_tickets)"
//	@Success		200		{object}	docs.MessageResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/sync/cursors/{object}/reset [post]
func (s *Server) handleResetCursor(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	objectName := r.PathValue("object")

	_, err := s.pool.Exec(ctx,
		"UPDATE sync_cursors SET last_modified_cursor = '1970-01-01T00:00:00Z', records_synced = 0 WHERE object_name = $1",
		objectName,
	)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to reset cursor")
		return
	}

	// Audit log for cursor reset
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionReset,
			ResourceType: audit.ResourceSync,
			ResourceID:   objectName,
			ResourceName: objectName,
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": fmt.Sprintf("cursor reset for %s", objectName),
	})
}

// Stats response
type Stats struct {
	RecordCounts map[string]int64 `json:"recordCounts"`
	TotalRecords int64            `json:"totalRecords"`
}

// handleStats returns database record counts
//
//	@Summary		Get database statistics
//	@Description	Returns record counts for all major database tables including companies, end users, opportunities, assets, and tasks
//	@Tags			sync
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	Stats
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/stats [get]
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	counts, err := s.getRecordCounts(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get stats")
		return
	}

	var total int64
	for _, c := range counts {
		total += c
	}

	s.jsonResponse(w, http.StatusOK, Stats{
		RecordCounts: counts,
		TotalRecords: total,
	})
}

// Helper to get cursors
func (s *Server) getCursors(ctx context.Context) ([]SyncCursor, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT object_name, last_modified_cursor, last_sync_at, records_synced, status, error_message FROM sync_cursors ORDER BY object_name",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cursors []SyncCursor
	for rows.Next() {
		var objectName string
		var lastModifiedCursor, lastSyncAt *time.Time
		var recordsSynced int64
		var status string
		var errorMessage *string

		if err := rows.Scan(&objectName, &lastModifiedCursor, &lastSyncAt, &recordsSynced, &status, &errorMessage); err != nil {
			continue
		}

		cursor := SyncCursor{
			ObjectName:    objectName,
			RecordsSynced: recordsSynced,
			Status:        status,
			ErrorMessage:  errorMessage,
		}

		if lastModifiedCursor != nil {
			cursor.LastModifiedCursor = lastModifiedCursor.Format(time.RFC3339)
		}
		if lastSyncAt != nil {
			t := lastSyncAt.Format(time.RFC3339)
			cursor.LastSyncAt = &t
		}

		cursors = append(cursors, cursor)
	}

	return cursors, nil
}

// Helper to get record counts
func (s *Server) getRecordCounts(ctx context.Context) (map[string]int64, error) {
	tables := []string{"companies", "end_users", "opportunities", "assets", "tasks"}
	counts := make(map[string]int64)

	for _, table := range tables {
		var count int64
		err := s.pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&count)
		if err != nil {
			continue
		}
		counts[table] = count
	}

	return counts, nil
}

// GoogleIntegrationSyncStatus represents sync status for a Google integration
type GoogleIntegrationSyncStatus struct {
	Email              string  `json:"email"`
	IsActive           bool    `json:"isActive"`
	GmailLastSyncAt    *string `json:"gmailLastSyncAt"`
	GmailStatus        string  `json:"gmailStatus"`
	GmailError         *string `json:"gmailError,omitempty"`
	CalendarLastSyncAt *string `json:"calendarLastSyncAt"`
	CalendarStatus     string  `json:"calendarStatus"`
	CalendarError      *string `json:"calendarError,omitempty"`
}

// GoogleSyncStatusResponse includes both aggregate and per-integration status
type GoogleSyncStatusResponse struct {
	Integrations []GoogleIntegrationSyncStatus `json:"integrations"`
	Summary      struct {
		Total           int `json:"total"`
		GmailSuccess    int `json:"gmailSuccess"`
		GmailFailed     int `json:"gmailFailed"`
		CalendarSuccess int `json:"calendarSuccess"`
		CalendarFailed  int `json:"calendarFailed"`
	} `json:"summary"`
}

// handleGoogleSyncStatus returns Google integration sync status (admin only)
//
//	@Summary		Get Google sync status
//	@Description	Returns detailed sync status for all Google Workspace integrations including Gmail and Calendar sync states per user. Admin access required.
//	@Tags			sync
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	GoogleSyncStatusResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/sync/google [get]
func (s *Server) handleGoogleSyncStatus(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	integrations, err := s.queries.ListGoogleIntegrationSyncStatus(ctx)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get Google sync status")
		return
	}

	resp := GoogleSyncStatusResponse{}

	for _, i := range integrations {
		status := GoogleIntegrationSyncStatus{
			Email:          i.ConnectedEmail,
			IsActive:       i.IsActive,
			GmailStatus:    i.GmailSyncStatus,
			CalendarStatus: i.CalendarSyncStatus,
		}

		if i.LastGmailSyncAt.Valid {
			t := i.LastGmailSyncAt.Time.Format(time.RFC3339)
			status.GmailLastSyncAt = &t
		}
		if i.LastCalendarSyncAt.Valid {
			t := i.LastCalendarSyncAt.Time.Format(time.RFC3339)
			status.CalendarLastSyncAt = &t
		}
		if i.GmailSyncError.Valid && i.GmailSyncError.String != "" {
			status.GmailError = &i.GmailSyncError.String
		}
		if i.CalendarSyncError.Valid && i.CalendarSyncError.String != "" {
			status.CalendarError = &i.CalendarSyncError.String
		}

		resp.Integrations = append(resp.Integrations, status)

		// Count for summary
		resp.Summary.Total++
		if i.GmailSyncStatus == "success" {
			resp.Summary.GmailSuccess++
		} else if i.GmailSyncStatus == "failed" {
			resp.Summary.GmailFailed++
		}
		if i.CalendarSyncStatus == "success" {
			resp.Summary.CalendarSuccess++
		} else if i.CalendarSyncStatus == "failed" {
			resp.Summary.CalendarFailed++
		}
	}

	s.jsonResponse(w, http.StatusOK, resp)
}
