package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5"

	"golang.org/x/oauth2/google"
)

// handleGetZendeskAttachment proxies a Zendesk attachment from GCS.
//
//	@Summary		Get Zendesk attachment
//	@Description	Downloads a Zendesk ticket attachment from GCS storage.
//	@Tags			tickets
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		octet-stream
//	@Param			id	path		string	true	"Attachment ID (UUID)"
//	@Success		200	{file}		binary	"Attachment content"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid attachment ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		404	{object}	docs.ErrorResponse	"Attachment not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Failure		501	{object}	docs.ErrorResponse	"Attachment serving not configured"
//	@Router			/zendesk/attachments/{id} [get]
func (s *Server) handleGetZendeskAttachment(w http.ResponseWriter, r *http.Request) {
	if s.zendeskAttachmentBucket == "" {
		s.errorResponse(w, http.StatusNotImplemented, "Zendesk attachment serving is not configured")
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Attachment ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid attachment ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	attachment, err := s.queries.GetZendeskAttachmentByID(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			s.errorResponse(w, http.StatusNotFound, "Attachment not found")
			return
		}
		s.logger.Error("failed to get zendesk attachment", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get attachment")
		return
	}

	// Lazy-initialize GCS HTTP client
	gcsClient, err := s.getGCSClient(ctx)
	if err != nil {
		s.logger.Error("failed to create GCS client", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to initialize storage client")
		return
	}

	// Fetch from GCS
	gcsURL := fmt.Sprintf("https://storage.googleapis.com/%s/%s", s.zendeskAttachmentBucket, attachment.GcsKey)
	req, err := http.NewRequestWithContext(ctx, "GET", gcsURL, nil)
	if err != nil {
		s.logger.Error("failed to create GCS request", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch attachment")
		return
	}

	resp, err := gcsClient.Do(req)
	if err != nil {
		s.logger.Error("failed to fetch from GCS", "error", err, "key", attachment.GcsKey)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch attachment")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		s.logger.Error("GCS returned non-200", "status", resp.StatusCode, "key", attachment.GcsKey)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch attachment from storage")
		return
	}

	// Stream the response to the client
	w.Header().Set("Content-Type", attachment.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, attachment.FileName))
	w.Header().Set("Cache-Control", "private, max-age=31536000")
	if resp.ContentLength > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", resp.ContentLength))
	}

	if _, err := io.Copy(w, resp.Body); err != nil {
		s.logger.Error("failed to stream attachment", "error", err)
	}
}

// gcsClient is lazily initialized for GCS access
var (
	gcsClientOnce sync.Once
	gcsHTTPClient *http.Client
	gcsClientErr  error
)

func (s *Server) getGCSClient(ctx context.Context) (*http.Client, error) {
	gcsClientOnce.Do(func() {
		gcsHTTPClient, gcsClientErr = google.DefaultClient(ctx, "https://www.googleapis.com/auth/devstorage.read_only")
	})
	return gcsHTTPClient, gcsClientErr
}
