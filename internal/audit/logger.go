package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// Action constants for audit logging
const (
	ActionLogin      = "login"
	ActionLogout     = "logout"
	ActionCreate     = "create"
	ActionUpdate     = "update"
	ActionDelete     = "delete"
	ActionConnect    = "connect"
	ActionDisconnect = "disconnect"
	ActionReset      = "reset"
	ActionDuplicate  = "duplicate"
	ActionSetDefault = "set_default"
)

// ResourceType constants for audit logging
const (
	ResourceAuth         = "auth"
	ResourceCompany      = "company"
	ResourceTask         = "task"
	ResourceGoal         = "goal"
	ResourceView         = "view"
	ResourceField        = "field"
	ResourceIntegration  = "integration"
	ResourceSync         = "sync"
	ResourceActivityType = "activity_type"
	ResourceActivityLog  = "activity_log"
)

// Entry represents an audit log entry to be recorded
type Entry struct {
	UserEmail    string
	UserName     string
	Action       string
	ResourceType string
	ResourceID   string
	ResourceName string
	Details      map[string]interface{}
	Request      *http.Request // Optional: to extract IP and User-Agent
}

// Logger provides audit logging functionality
type Logger struct {
	queries db.Querier
	logger  *slog.Logger
}

// NewLogger creates a new audit logger
func NewLogger(queries db.Querier, logger *slog.Logger) *Logger {
	return &Logger{
		queries: queries,
		logger:  logger,
	}
}

// Log records an audit log entry
func (l *Logger) Log(ctx context.Context, entry Entry) {
	// Extract IP and User-Agent from request if available
	var ipAddress, userAgent string
	if entry.Request != nil {
		ipAddress = getClientIP(entry.Request)
		userAgent = entry.Request.UserAgent()
	}

	// Serialize details to JSON
	var detailsJSON []byte
	if entry.Details != nil {
		var err error
		detailsJSON, err = json.Marshal(entry.Details)
		if err != nil {
			l.logger.Error("failed to marshal audit details", "error", err)
			detailsJSON = nil
		}
	}

	// Create the audit log entry
	params := db.CreateAuditLogParams{
		UserEmail:    entry.UserEmail,
		UserName:     pgtype.Text{String: entry.UserName, Valid: entry.UserName != ""},
		Action:       entry.Action,
		ResourceType: entry.ResourceType,
		ResourceID:   pgtype.Text{String: entry.ResourceID, Valid: entry.ResourceID != ""},
		ResourceName: pgtype.Text{String: entry.ResourceName, Valid: entry.ResourceName != ""},
		Details:      detailsJSON,
		IpAddress:    pgtype.Text{String: ipAddress, Valid: ipAddress != ""},
		UserAgent:    pgtype.Text{String: userAgent, Valid: userAgent != ""},
	}

	_, err := l.queries.CreateAuditLog(ctx, params)
	if err != nil {
		l.logger.Error("failed to create audit log",
			"error", err,
			"user", entry.UserEmail,
			"action", entry.Action,
			"resource_type", entry.ResourceType,
			"resource_id", entry.ResourceID,
		)
		return
	}

	l.logger.Debug("audit log created",
		"user", entry.UserEmail,
		"action", entry.Action,
		"resource_type", entry.ResourceType,
		"resource_id", entry.ResourceID,
	)
}

// LogAsync records an audit log entry asynchronously (fire and forget)
func (l *Logger) LogAsync(ctx context.Context, entry Entry) {
	go func() {
		// Create a new context that won't be canceled when the request completes
		l.Log(context.Background(), entry)
	}()
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxied requests)
	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		// Take the first IP in the chain
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}

	// Check X-Real-IP header
	xri := r.Header.Get("X-Real-IP")
	if xri != "" {
		return xri
	}

	// Fall back to RemoteAddr
	// Use net.SplitHostPort to properly handle both IPv4 and IPv6 addresses
	// This correctly strips brackets from IPv6 (e.g., "[::1]:8080" → "::1")
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
