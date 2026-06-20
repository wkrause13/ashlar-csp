package tools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// GetGoalQuerier is the DB surface used by get_account_goal.
type GetGoalQuerier interface {
	GetAccountGoal(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error)
	ListGoalLinkedActivitiesByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error)
}

type GetGoalInput struct {
	GoalID string `json:"goal_id"`
}

// GoalActivityAttribution is an activity linked to the goal with its attribution metadata.
type GoalActivityAttribution struct {
	ID                string  `json:"id"`
	SourceType        string  `json:"sourceType"`
	SourceRecordID    string  `json:"sourceRecordId,omitempty"`
	ConversationKey   string  `json:"conversationKey,omitempty"`
	Title             string  `json:"title,omitempty"`
	Preview           string  `json:"preview,omitempty"`
	ActivityDate      string  `json:"activityDate,omitempty"`
	Rationale         *string `json:"rationale,omitempty"`
	EvidenceStrength  string  `json:"evidenceStrength,omitempty"`
	ActivityTypeName  string  `json:"activityTypeName,omitempty"`
	CreatedByAgent    *string `json:"createdByAgent,omitempty"`
	LastEditedByAgent *string `json:"lastEditedByAgent,omitempty"`
}

type GoalDetail struct {
	GoalSummary
	Activities []GoalActivityAttribution `json:"activities"`
}

type GetGoalOutput struct {
	Goal GoalDetail `json:"goal"`
}

type GetGoalHandler struct {
	queries GetGoalQuerier
	logger  *slog.Logger
}

func NewGetGoalHandler(queries GetGoalQuerier, logger *slog.Logger) *GetGoalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &GetGoalHandler{queries: queries, logger: logger}
}

func (h *GetGoalHandler) Execute(ctx context.Context, input *GetGoalInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.GoalID) == "" {
		return NewToolError("goal_id is required"), nil
	}

	goalID, err := scanUUID(input.GoalID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	row, err := h.queries.GetAccountGoal(queryCtx, goalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewToolError("goal not found"), nil
		}
		h.logger.Error("get_account_goal failed", "goal_id", input.GoalID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to fetch goal: %v", err)), nil
	}

	summary := GoalSummary{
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
	}

	activities := make([]GoalActivityAttribution, 0)
	linked, err := h.queries.ListGoalLinkedActivitiesByCompany(queryCtx, row.CompanyID)
	if err != nil {
		h.logger.Warn("list linked activities failed", "company_id", uuidToString(row.CompanyID), "error", err)
	} else {
		goalIDString := uuidToString(row.ID)
		for _, activity := range linked {
			if uuidToString(activity.GoalID) != goalIDString {
				continue
			}
			entry := GoalActivityAttribution{
				SourceType:        activity.SourceType,
				Title:             activity.Title,
				Preview:           activity.Preview,
				ActivityDate:      formatPgTimestamp(activity.ActivityDate),
				Rationale:         pgTextToPtr(activity.Rationale),
				EvidenceStrength:  goalPriorityOrMedium(activity.EvidenceStrength),
				ActivityTypeName:  pgTextToString(activity.ActivityTypeName),
				CreatedByAgent:    pgTextToPtr(activity.CreatedByAgent),
				LastEditedByAgent: pgTextToPtr(activity.LastEditedByAgent),
			}
			if activity.SourceRecordID.Valid {
				entry.SourceRecordID = uuidToString(activity.SourceRecordID)
				entry.ID = entry.SourceRecordID
			}
			if activity.ConversationKey.Valid {
				entry.ConversationKey = activity.ConversationKey.String
				if entry.ID == "" {
					entry.ID = activity.ConversationKey.String
				}
			}
			activities = append(activities, entry)
		}
	}

	return NewToolResult(&GetGoalOutput{Goal: GoalDetail{GoalSummary: summary, Activities: activities}}), nil
}
