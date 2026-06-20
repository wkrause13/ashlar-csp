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

// AttributeGoalActivityQuerier is the DB surface used by attribute_goal_activity.
type AttributeGoalActivityQuerier interface {
	ListGoalSummariesByCompanyAndIDs(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error)
	ClearGoalLinksBySourceRecord(ctx context.Context, arg db.ClearGoalLinksBySourceRecordParams) error
	ClearGoalLinksByConversationKey(ctx context.Context, arg db.ClearGoalLinksByConversationKeyParams) error
	AddGoalActivityLink(ctx context.Context, arg db.AddGoalActivityLinkParams) error
	GetTicketIDByCommentID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
}

type GoalAttributionItem struct {
	GoalID           string  `json:"goal_id"`
	Rationale        *string `json:"rationale,omitempty"`
	EvidenceStrength *string `json:"evidence_strength,omitempty"`
}

type AttributeGoalActivityInput struct {
	CompanyID        string                `json:"company_id"`
	SourceType       string                `json:"source_type"`
	SourceRecordID   *string               `json:"source_record_id,omitempty"`
	ConversationKey  *string               `json:"conversation_key,omitempty"`
	GoalAttributions []GoalAttributionItem `json:"goal_attributions"`
}

type AttributedGoal struct {
	GoalID           string  `json:"goalId"`
	Title            string  `json:"title"`
	Status           string  `json:"status"`
	Rationale        *string `json:"rationale,omitempty"`
	EvidenceStrength string  `json:"evidenceStrength"`
}

type AttributeGoalActivityOutput struct {
	SourceType       string           `json:"sourceType"`
	SourceRecordID   string           `json:"sourceRecordId,omitempty"`
	ConversationKey  string           `json:"conversationKey,omitempty"`
	AttributedGoals  []AttributedGoal `json:"attributedGoals"`
	AttributionCount int              `json:"attributionCount"`
}

type AttributeGoalActivityHandler struct {
	queries AttributeGoalActivityQuerier
	logger  *slog.Logger
	userID  pgtype.UUID
}

func NewAttributeGoalActivityHandler(queries AttributeGoalActivityQuerier, logger *slog.Logger) *AttributeGoalActivityHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AttributeGoalActivityHandler{queries: queries, logger: logger}
}

// SetUserID attributes link creations to the calling user.
func (h *AttributeGoalActivityHandler) SetUserID(userID pgtype.UUID) {
	h.userID = userID
}

var allowedAttributionSources = map[string]struct{}{
	"activity_log":   {},
	"gmail_email":    {},
	"calendar_event": {},
	"gong_call":      {},
	"zendesk_ticket": {},
	// zendesk_comment is accepted at the input boundary and translated to
	// zendesk_ticket below so agents can pass through whatever source_type
	// the discovery tools returned (interactions tracks zendesk at comment
	// granularity, but attributions are stored at ticket granularity).
	"zendesk_comment": {},
	// github_issue is the UUID id from github_issues (returned by
	// get_open_issues with sourceSystem='github'). Useful for attributing
	// open feature requests / bugs to account goals.
	"github_issue": {},
}

func (h *AttributeGoalActivityHandler) Execute(ctx context.Context, input *AttributeGoalActivityInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.CompanyID) == "" {
		return NewToolError("company_id is required"), nil
	}
	sourceType := strings.TrimSpace(input.SourceType)
	if _, ok := allowedAttributionSources[sourceType]; !ok {
		return NewToolError("invalid source_type"), nil
	}
	if len(input.GoalAttributions) == 0 {
		return NewToolError("goal_attributions is required"), nil
	}

	companyID, err := scanUUID(input.CompanyID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	var sourceRecordID pgtype.UUID
	var conversationKey pgtype.Text
	if sourceType == "gmail_email" {
		if input.ConversationKey == nil || strings.TrimSpace(*input.ConversationKey) == "" {
			return NewToolError("conversation_key is required for gmail_email"), nil
		}
		conversationKey = pgtype.Text{String: strings.TrimSpace(*input.ConversationKey), Valid: true}
	} else {
		if input.SourceRecordID == nil || strings.TrimSpace(*input.SourceRecordID) == "" {
			return NewToolError("source_record_id is required"), nil
		}
		parsed, err := scanUUID(strings.TrimSpace(*input.SourceRecordID))
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid source_record_id: %v", err)), nil
		}
		sourceRecordID = parsed
	}

	// Translate zendesk_comment (interactions granularity) to zendesk_ticket
	// (attribution granularity). Discovery tools surface zendesk evidence as
	// zendesk_comment with the comment's UUID; we resolve to the parent
	// ticket so the read-side join in ListGoalLinkedActivitiesByCompany
	// finds the ticket and returns its real date.
	if sourceType == "zendesk_comment" {
		ticketID, err := h.queries.GetTicketIDByCommentID(ctx, sourceRecordID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return NewToolError("zendesk comment not found; pass the parent zendesk_ticket id directly or use a comment surfaced by the discovery tools"), nil
			}
			h.logger.Error("resolve ticket id from comment failed", "error", err)
			return NewToolError("Failed to resolve zendesk comment to ticket"), nil
		}
		sourceType = "zendesk_ticket"
		sourceRecordID = ticketID
	}

	goalIDs := make([]pgtype.UUID, 0, len(input.GoalAttributions))
	metadataByGoal := make(map[string]GoalAttributionItem, len(input.GoalAttributions))
	seen := make(map[string]struct{}, len(input.GoalAttributions))
	for _, attribution := range input.GoalAttributions {
		raw := strings.TrimSpace(attribution.GoalID)
		if raw == "" {
			return NewToolError("goal_attributions[].goal_id is required"), nil
		}
		goalID, err := scanUUID(raw)
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
		}
		key := uuidToString(goalID)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		goalIDs = append(goalIDs, goalID)

		strength := "medium"
		if attribution.EvidenceStrength != nil && strings.TrimSpace(*attribution.EvidenceStrength) != "" {
			strength = strings.TrimSpace(*attribution.EvidenceStrength)
		}
		if !isGoalPriority(strength) {
			return NewToolError("invalid evidence_strength"), nil
		}
		item := attribution
		trimmedStrength := strength
		item.EvidenceStrength = &trimmedStrength
		metadataByGoal[key] = item
	}

	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	goalSummaries, err := h.queries.ListGoalSummariesByCompanyAndIDs(queryCtx, db.ListGoalSummariesByCompanyAndIDsParams{
		CompanyID: companyID,
		Column2:   goalIDs,
	})
	if err != nil {
		h.logger.Error("list goal summaries failed", "error", err)
		return NewToolError("Failed to validate goals"), nil
	}
	if len(goalSummaries) != len(goalIDs) {
		return NewToolError("one or more goal IDs are not valid for this company"), nil
	}

	if conversationKey.Valid {
		if err := h.queries.ClearGoalLinksByConversationKey(queryCtx, db.ClearGoalLinksByConversationKeyParams{
			CompanyID:       companyID,
			SourceType:      sourceType,
			ConversationKey: conversationKey,
		}); err != nil {
			h.logger.Error("clear links by conversation failed", "error", err)
			return NewToolError("Failed to clear existing links"), nil
		}
	} else {
		if err := h.queries.ClearGoalLinksBySourceRecord(queryCtx, db.ClearGoalLinksBySourceRecordParams{
			CompanyID:      companyID,
			SourceType:     sourceType,
			SourceRecordID: sourceRecordID,
		}); err != nil {
			h.logger.Error("clear links by source record failed", "error", err)
			return NewToolError("Failed to clear existing links"), nil
		}
	}

	output := &AttributeGoalActivityOutput{
		SourceType:      sourceType,
		ConversationKey: pgTextToString(conversationKey),
		AttributedGoals: make([]AttributedGoal, 0, len(goalSummaries)),
	}
	if sourceRecordID.Valid {
		output.SourceRecordID = uuidToString(sourceRecordID)
	}

	for _, summary := range goalSummaries {
		key := uuidToString(summary.ID)
		item := metadataByGoal[key]
		strength := "medium"
		if item.EvidenceStrength != nil {
			strength = *item.EvidenceStrength
		}
		rationale := pgtype.Text{}
		if item.Rationale != nil {
			trimmed := strings.TrimSpace(*item.Rationale)
			if trimmed != "" {
				rationale = pgtype.Text{String: trimmed, Valid: true}
			}
		}

		if err := h.queries.AddGoalActivityLink(queryCtx, db.AddGoalActivityLinkParams{
			GoalID:           summary.ID,
			CompanyID:        companyID,
			SourceType:       sourceType,
			SourceRecordID:   sourceRecordID,
			ConversationKey:  conversationKey,
			Rationale:        rationale,
			EvidenceStrength: strength,
			CreatedByUserID:  h.userID,
			CreatedByAgent:   pgtype.Text{String: "mcp", Valid: true},
		}); err != nil {
			h.logger.Error("add goal activity link failed", "goal_id", key, "error", err)
			return NewToolError("Failed to create attribution link"), nil
		}

		output.AttributedGoals = append(output.AttributedGoals, AttributedGoal{
			GoalID:           key,
			Title:            summary.Title,
			Status:           summary.Status,
			Rationale:        pgTextToPtr(rationale),
			EvidenceStrength: strength,
		})
	}
	output.AttributionCount = len(output.AttributedGoals)

	h.logger.Info("attribute_goal_activity completed",
		"company_id", input.CompanyID,
		"source_type", sourceType,
		"count", output.AttributionCount)

	return NewToolResult(output), nil
}
