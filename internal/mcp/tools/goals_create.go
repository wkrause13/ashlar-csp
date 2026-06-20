package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// CreateGoalQuerier is the DB surface used by create_account_goal.
type CreateGoalQuerier interface {
	CreateAccountGoal(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error)
}

type CreateGoalInput struct {
	CompanyID         string   `json:"company_id"`
	Title             string   `json:"title"`
	GoalStatement     *string  `json:"goal_statement,omitempty"`
	WhyThisMatters    *string  `json:"why_this_matters,omitempty"`
	EvidenceSummary   *string  `json:"evidence_summary,omitempty"`
	SuccessIndicators []string `json:"success_indicators,omitempty"`
	Priority          *string  `json:"priority,omitempty"`
	Status            *string  `json:"status,omitempty"`
	OwnerUserID       *string  `json:"owner_user_id,omitempty"`
	StartDate         *string  `json:"start_date,omitempty"`
	TargetDate        *string  `json:"target_date,omitempty"`
}

type CreateGoalOutput struct {
	Goal GoalSummary `json:"goal"`
}

type CreateGoalHandler struct {
	queries CreateGoalQuerier
	logger  *slog.Logger
	userID  pgtype.UUID
}

func NewCreateGoalHandler(queries CreateGoalQuerier, logger *slog.Logger) *CreateGoalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &CreateGoalHandler{queries: queries, logger: logger}
}

// SetUserID attributes the created goal to the calling user.
func (h *CreateGoalHandler) SetUserID(userID pgtype.UUID) {
	h.userID = userID
}

func (h *CreateGoalHandler) Execute(ctx context.Context, input *CreateGoalInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.CompanyID) == "" {
		return NewToolError("company_id is required"), nil
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return NewToolError("title is required"), nil
	}

	companyID, err := scanUUID(input.CompanyID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	status := "on_track"
	if input.Status != nil && strings.TrimSpace(*input.Status) != "" {
		status = strings.TrimSpace(*input.Status)
	}
	if !isGoalStatus(status) {
		return NewToolError("invalid status"), nil
	}

	priority := "medium"
	if input.Priority != nil && strings.TrimSpace(*input.Priority) != "" {
		priority = strings.TrimSpace(*input.Priority)
	}
	if !isGoalPriority(priority) {
		return NewToolError("invalid priority"), nil
	}

	successIndicators, err := marshalIndicators(input.SuccessIndicators)
	if err != nil {
		return NewToolError("invalid success_indicators"), nil
	}

	ownerUserID := h.userID
	if input.OwnerUserID != nil && strings.TrimSpace(*input.OwnerUserID) != "" {
		parsed, err := scanUUID(strings.TrimSpace(*input.OwnerUserID))
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid owner_user_id: %v", err)), nil
		}
		ownerUserID = parsed
	}
	if !ownerUserID.Valid {
		return NewToolError("owner_user_id is required when no authenticated user is available"), nil
	}

	params := db.CreateAccountGoalParams{
		CompanyID:         companyID,
		Title:             title,
		GoalStatement:     optionalText(input.GoalStatement),
		WhyThisMatters:    optionalText(input.WhyThisMatters),
		EvidenceSummary:   optionalText(input.EvidenceSummary),
		SuccessIndicators: successIndicators,
		Priority:          priority,
		Status:            status,
		OwnerUserID:       ownerUserID,
		CreatedByAgent:    pgtype.Text{String: "mcp", Valid: true},
	}
	if input.StartDate != nil && strings.TrimSpace(*input.StartDate) != "" {
		parsed, err := parseGoalDate(*input.StartDate)
		if err != nil {
			return NewToolError("invalid start_date"), nil
		}
		params.StartDate = parsed
	}
	if input.TargetDate != nil && strings.TrimSpace(*input.TargetDate) != "" {
		parsed, err := parseGoalDate(*input.TargetDate)
		if err != nil {
			return NewToolError("invalid target_date"), nil
		}
		params.TargetDate = parsed
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	row, err := h.queries.CreateAccountGoal(queryCtx, params)
	if err != nil {
		h.logger.Error("create_account_goal failed", "company_id", input.CompanyID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to create goal: %v", err)), nil
	}

	h.logger.Info("create_account_goal completed",
		"company_id", input.CompanyID,
		"goal_id", uuidToString(row.ID),
		"title", row.Title)

	return NewToolResult(&CreateGoalOutput{Goal: GoalSummary{
		ID:                uuidToString(row.ID),
		Title:             row.Title,
		Status:            row.Status,
		Priority:          goalPriorityOrMedium(row.Priority),
		GoalStatement:     pgTextToPtr(row.GoalStatement),
		WhyThisMatters:    pgTextToPtr(row.WhyThisMatters),
		EvidenceSummary:   pgTextToPtr(row.EvidenceSummary),
		SuccessIndicators: decodeSuccessIndicators(row.SuccessIndicators),
		OwnerUserID:       uuidToString(row.OwnerUserID),
		OwnerName:         pgTextToString(row.OwnerName),
		StartDate:         formatPgDate(row.StartDate),
		TargetDate:        formatPgDate(row.TargetDate),
		CreatedByAgent:    pgTextToPtr(row.CreatedByAgent),
		LastEditedByAgent: pgTextToPtr(row.LastEditedByAgent),
		CreatedAt:         formatPgTimestamp(row.CreatedAt),
		UpdatedAt:         formatPgTimestamp(row.UpdatedAt),
	}}), nil
}

func isGoalStatus(value string) bool {
	switch value {
	case "on_track", "at_risk", "off_track", "complete":
		return true
	}
	return false
}

func isGoalPriority(value string) bool {
	switch value {
	case "low", "medium", "high":
		return true
	}
	return false
}

func optionalText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: trimmed, Valid: true}
}

func marshalIndicators(indicators []string) ([]byte, error) {
	normalized := make([]string, 0, len(indicators))
	for _, indicator := range indicators {
		trimmed := strings.TrimSpace(indicator)
		if trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	return json.Marshal(normalized)
}

func parseGoalDate(value string) (pgtype.Date, error) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: parsed, Valid: true}, nil
}
