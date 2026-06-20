package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// UpdateGoalQuerier is the DB surface used by update_account_goal.
type UpdateGoalQuerier interface {
	UpdateAccountGoal(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error)
}

// NullableString lets callers distinguish "unset" from "clear to null".
type NullableString struct {
	Set   bool
	Value *string
}

// UnmarshalJSON allows `null` to mean "clear the field", absent to mean "leave alone",
// and a string to mean "set".
func (n *NullableString) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	n.Value = &s
	return nil
}

type UpdateGoalInput struct {
	GoalID            string         `json:"goal_id"`
	Title             *string        `json:"title,omitempty"`
	GoalStatement     NullableString `json:"goal_statement,omitempty"`
	WhyThisMatters    NullableString `json:"why_this_matters,omitempty"`
	EvidenceSummary   NullableString `json:"evidence_summary,omitempty"`
	SuccessIndicators *[]string      `json:"success_indicators,omitempty"`
	Priority          *string        `json:"priority,omitempty"`
	Status            *string        `json:"status,omitempty"`
	OwnerUserID       *string        `json:"owner_user_id,omitempty"`
	StartDate         NullableString `json:"start_date,omitempty"`
	TargetDate        NullableString `json:"target_date,omitempty"`
}

type UpdateGoalOutput struct {
	Goal GoalSummary `json:"goal"`
}

type UpdateGoalHandler struct {
	queries UpdateGoalQuerier
	logger  *slog.Logger
}

func NewUpdateGoalHandler(queries UpdateGoalQuerier, logger *slog.Logger) *UpdateGoalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UpdateGoalHandler{queries: queries, logger: logger}
}

func (h *UpdateGoalHandler) Execute(ctx context.Context, input *UpdateGoalInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.GoalID) == "" {
		return NewToolError("goal_id is required"), nil
	}

	goalID, err := scanUUID(input.GoalID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
	}

	params := db.UpdateAccountGoalParams{
		ID:                goalID,
		LastEditedByAgent: pgtype.Text{String: "mcp", Valid: true},
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return NewToolError("title cannot be empty"), nil
		}
		params.TitleSet = true
		params.Title = title
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if !isGoalStatus(status) {
			return NewToolError("invalid status"), nil
		}
		params.StatusSet = true
		params.Status = status
	}
	if input.Priority != nil {
		priority := strings.TrimSpace(*input.Priority)
		if !isGoalPriority(priority) {
			return NewToolError("invalid priority"), nil
		}
		params.PrioritySet = true
		params.Priority = priority
	}
	if input.OwnerUserID != nil {
		ownerID, err := scanUUID(strings.TrimSpace(*input.OwnerUserID))
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid owner_user_id: %v", err)), nil
		}
		params.OwnerUserIDSet = true
		params.OwnerUserID = ownerID
	}
	applyNullableText(input.GoalStatement, &params.ClearGoalStatement, &params.GoalStatementSet, &params.GoalStatement)
	applyNullableText(input.WhyThisMatters, &params.ClearWhyThisMatters, &params.WhyThisMattersSet, &params.WhyThisMatters)
	applyNullableText(input.EvidenceSummary, &params.ClearEvidenceSummary, &params.EvidenceSummarySet, &params.EvidenceSummary)
	if input.SuccessIndicators != nil {
		indicators, err := marshalIndicators(*input.SuccessIndicators)
		if err != nil {
			return NewToolError("invalid success_indicators"), nil
		}
		params.SuccessIndicatorsSet = true
		params.SuccessIndicators = indicators
	}
	if input.StartDate.Set {
		if input.StartDate.Value == nil {
			params.ClearStartDate = true
		} else {
			parsed, err := parseGoalDate(*input.StartDate.Value)
			if err != nil {
				return NewToolError("invalid start_date"), nil
			}
			params.StartDateSet = true
			params.StartDate = parsed
		}
	}
	if input.TargetDate.Set {
		if input.TargetDate.Value == nil {
			params.ClearTargetDate = true
		} else {
			parsed, err := parseGoalDate(*input.TargetDate.Value)
			if err != nil {
				return NewToolError("invalid target_date"), nil
			}
			params.TargetDateSet = true
			params.TargetDate = parsed
		}
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	row, err := h.queries.UpdateAccountGoal(queryCtx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewToolError("goal not found"), nil
		}
		h.logger.Error("update_account_goal failed", "goal_id", input.GoalID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to update goal: %v", err)), nil
	}

	return NewToolResult(&UpdateGoalOutput{Goal: GoalSummary{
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

func applyNullableText(patch NullableString, clear *bool, set *bool, value *pgtype.Text) {
	if !patch.Set {
		return
	}
	if patch.Value == nil {
		*clear = true
		return
	}
	trimmed := strings.TrimSpace(*patch.Value)
	if trimmed == "" {
		*clear = true
		return
	}
	*set = true
	*value = pgtype.Text{String: trimmed, Valid: true}
}
