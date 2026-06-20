package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctConversationQuerier defines the database interface for conversation details
type AcctConversationQuerier interface {
	GetGmailEmailByID(ctx context.Context, id pgtype.UUID) (db.GetGmailEmailByIDRow, error)
	GetGongCallByID(ctx context.Context, id pgtype.UUID) (db.GetGongCallByIDRow, error)
	GetTicketByID(ctx context.Context, id pgtype.UUID) (db.GetTicketByIDRow, error)
	GetTicketByZendeskID(ctx context.Context, ticketID string) (db.GetTicketByZendeskIDRow, error)
	GetCalendarEventByID(ctx context.Context, id pgtype.UUID) (db.GetCalendarEventByIDRow, error)
	GetActivityLogByID(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error)
}

// AcctConversationInput is the input for get_conversation_details
type AcctConversationInput struct {
	CompanyID  string `json:"company_id"`
	SourceType string `json:"source_type"`
	RecordID   string `json:"record_id"`
}

// AcctConversationHandler handles the get_conversation_details MCP tool
type AcctConversationHandler struct {
	queries AcctConversationQuerier
	logger  *slog.Logger
}

// NewAcctConversationHandler creates a new handler for conversation details
func NewAcctConversationHandler(queries AcctConversationQuerier, logger *slog.Logger) *AcctConversationHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctConversationHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_conversation_details tool
func (h *AcctConversationHandler) Execute(ctx context.Context, input *AcctConversationInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}
	if input.SourceType == "" || input.RecordID == "" {
		return NewToolError("source_type and record_id are required"), nil
	}

	h.logger.Info("executing get_conversation_details",
		"company_id", input.CompanyID,
		"source_type", input.SourceType,
		"record_id", input.RecordID)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var result map[string]interface{}

	// For zendesk_ticket, try looking up by ticket number if record_id isn't a UUID
	if input.SourceType == "zendesk_ticket" {
		var recordUUID pgtype.UUID
		if err := recordUUID.Scan(input.RecordID); err != nil {
			// Not a UUID — treat as Zendesk ticket number
			ticket, err := h.queries.GetTicketByZendeskID(queryCtx, input.RecordID)
			if err != nil {
				return NewToolError(fmt.Sprintf("Ticket #%s not found: %v", input.RecordID, err)), nil
			}
			result = map[string]interface{}{
				"type":          "ticket",
				"ticketId":      ticket.TicketID,
				"subject":       pgTextToPtr(ticket.Subject),
				"description":   pgTextToPtr(ticket.Description),
				"status":        ticket.Status,
				"priority":      pgTextToPtr(ticket.Priority),
				"requesterName": pgTextToPtr(ticket.RequesterName),
				"assigneeName":  pgTextToPtr(ticket.AssigneeName),
			}
			h.logger.Info("get_conversation_details completed",
				"source_type", input.SourceType,
				"ticket_number", input.RecordID,
				"duration", time.Since(start))
			return NewToolResult(result), nil
		}
		// Valid UUID — look up by internal ID
		ticket, err := h.queries.GetTicketByID(queryCtx, recordUUID)
		if err != nil {
			return NewToolError(fmt.Sprintf("Ticket not found: %v", err)), nil
		}
		result = map[string]interface{}{
			"type":          "ticket",
			"ticketId":      ticket.TicketID,
			"subject":       pgTextToPtr(ticket.Subject),
			"description":   pgTextToPtr(ticket.Description),
			"status":        ticket.Status,
			"priority":      pgTextToPtr(ticket.Priority),
			"requesterName": pgTextToPtr(ticket.RequesterName),
			"assigneeName":  pgTextToPtr(ticket.AssigneeName),
		}
		h.logger.Info("get_conversation_details completed",
			"source_type", input.SourceType,
			"duration", time.Since(start))
		return NewToolResult(result), nil
	}

	var recordUUID pgtype.UUID
	if err := recordUUID.Scan(input.RecordID); err != nil {
		return NewToolError("Invalid record_id format"), nil
	}

	switch input.SourceType {
	case "gmail_email":
		email, err := h.queries.GetGmailEmailByID(queryCtx, recordUUID)
		if err != nil {
			return NewToolError(fmt.Sprintf("Email not found: %v", err)), nil
		}
		result = map[string]interface{}{
			"type":    "email",
			"from":    email.FromAddress,
			"subject": pgTextToPtr(email.Subject),
			"body":    pgTextToPtr(email.BodyText),
		}
		if email.ReceivedAt.Valid {
			result["date"] = email.ReceivedAt.Time.Format("2006-01-02 15:04")
		}

	case "gong_call":
		call, err := h.queries.GetGongCallByID(queryCtx, recordUUID)
		if err != nil {
			return NewToolError(fmt.Sprintf("Call not found: %v", err)), nil
		}
		result = map[string]interface{}{
			"type":  "call",
			"title": pgTextToString(call.Title),
			"brief": pgTextToPtr(call.Brief),
		}
		if call.StartedAt.Valid {
			result["date"] = call.StartedAt.Time.Format("2006-01-02 15:04")
		}
		if call.DurationSeconds.Valid {
			result["durationSec"] = call.DurationSeconds.Int32
		}

	case "calendar_event":
		event, err := h.queries.GetCalendarEventByID(queryCtx, recordUUID)
		if err != nil {
			return NewToolError(fmt.Sprintf("Event not found: %v", err)), nil
		}
		result = map[string]interface{}{
			"type":        "meeting",
			"title":       pgTextToPtr(event.Title),
			"description": pgTextToPtr(event.Description),
			"location":    pgTextToPtr(event.Location),
		}
		if event.StartTime.Valid {
			result["startTime"] = event.StartTime.Time.Format("2006-01-02 15:04")
		}
		if event.EndTime.Valid {
			result["endTime"] = event.EndTime.Time.Format("2006-01-02 15:04")
		}

	case "activity_log":
		logEntry, err := h.queries.GetActivityLogByID(queryCtx, recordUUID)
		if err != nil {
			return NewToolError(fmt.Sprintf("Activity log not found: %v", err)), nil
		}
		result = map[string]interface{}{
			"type":             "activity_log",
			"subject":          pgTextToPtr(logEntry.Subject),
			"content":          pgTextToPtr(logEntry.Content),
			"activityTypeName": pgTextToPtr(logEntry.ActivityTypeName),
		}
		if logEntry.ActivityDate.Valid {
			result["activityDate"] = logEntry.ActivityDate.Time.Format("2006-01-02 15:04")
		}
		if logEntry.CreatedByEmail.Valid {
			result["createdBy"] = logEntry.CreatedByEmail.String
		}

	default:
		return NewToolError(fmt.Sprintf("Unsupported source_type: %s", input.SourceType)), nil
	}

	h.logger.Info("get_conversation_details completed",
		"source_type", input.SourceType,
		"duration", time.Since(start))

	return NewToolResult(result), nil
}
