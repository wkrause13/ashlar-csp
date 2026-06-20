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

// ListGoalsQuerier is the DB surface used by list_account_goals.
type ListGoalsQuerier interface {
	ListCompanyGoals(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error)
}

type ListGoalsInput struct {
	CompanyID        string `json:"company_id"`
	IncludeCompleted bool   `json:"include_completed,omitempty"`
}

// GoalSummary is the flat listing representation.
type GoalSummary struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Status            string   `json:"status"`
	Priority          string   `json:"priority"`
	GoalStatement     *string  `json:"goalStatement,omitempty"`
	WhyThisMatters    *string  `json:"whyThisMatters,omitempty"`
	EvidenceSummary   *string  `json:"evidenceSummary,omitempty"`
	SuccessIndicators []string `json:"successIndicators"`
	OwnerUserID       string   `json:"ownerUserId,omitempty"`
	OwnerName         string   `json:"ownerName,omitempty"`
	StartDate         string   `json:"startDate,omitempty"`
	TargetDate        string   `json:"targetDate,omitempty"`
	CreatedByAgent    *string  `json:"createdByAgent,omitempty"`
	LastEditedByAgent *string  `json:"lastEditedByAgent,omitempty"`
	CreatedAt         string   `json:"createdAt,omitempty"`
	UpdatedAt         string   `json:"updatedAt,omitempty"`
}

type ListGoalsOutput struct {
	Goals      []GoalSummary `json:"goals"`
	TotalCount int           `json:"totalCount"`
}

type ListGoalsHandler struct {
	queries ListGoalsQuerier
	logger  *slog.Logger
}

func NewListGoalsHandler(queries ListGoalsQuerier, logger *slog.Logger) *ListGoalsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ListGoalsHandler{queries: queries, logger: logger}
}

func (h *ListGoalsHandler) Execute(ctx context.Context, input *ListGoalsInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.CompanyID) == "" {
		return NewToolError("company_id is required"), nil
	}

	companyID, err := scanUUID(input.CompanyID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	start := time.Now()
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	rows, err := h.queries.ListCompanyGoals(queryCtx, companyID)
	if err != nil {
		h.logger.Error("list_account_goals failed", "company_id", input.CompanyID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to list goals: %v", err)), nil
	}

	goals := make([]GoalSummary, 0, len(rows))
	for _, row := range rows {
		if !input.IncludeCompleted && row.Status == "complete" {
			continue
		}
		goals = append(goals, GoalSummary{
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
		})
	}

	h.logger.Info("list_account_goals completed",
		"company_id", input.CompanyID,
		"count", len(goals),
		"duration", time.Since(start))

	return NewToolResult(&ListGoalsOutput{Goals: goals, TotalCount: len(goals)}), nil
}

func goalPriorityOrMedium(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "medium"
	}
	return value
}

func decodeSuccessIndicators(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var indicators []string
	if err := json.Unmarshal(raw, &indicators); err != nil {
		return []string{}
	}
	if indicators == nil {
		return []string{}
	}
	return indicators
}

func formatPgDate(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

func formatPgTimestamp(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format(time.RFC3339)
}
