package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"text/template"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/triggers"
)

// SlackExecutor executes Slack notification actions
type SlackExecutor struct {
	queries    db.Querier
	logger     *slog.Logger
	httpClient *http.Client
}

// NewSlackExecutor creates a new Slack executor
func NewSlackExecutor(queries db.Querier, logger *slog.Logger) *SlackExecutor {
	return &SlackExecutor{
		queries: queries,
		logger:  logger,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Type returns the action type
func (e *SlackExecutor) Type() triggers.ActionType {
	return triggers.ActionTypeSlackMessage
}

// Execute sends a Slack notification
func (e *SlackExecutor) Execute(
	ctx context.Context,
	trigger *triggers.Trigger,
	entity triggers.Entity,
	action triggers.Action,
) (*triggers.ActionResult, error) {
	var cfg triggers.SlackMessageConfig
	if err := json.Unmarshal(action.Config, &cfg); err != nil {
		return nil, fmt.Errorf("parsing slack config: %w", err)
	}

	// Get webhook by ID (from action.SlackWebhookID)
	if action.SlackWebhookID == nil {
		return nil, fmt.Errorf("slack_message action missing slack_webhook_id")
	}
	webhook, err := e.queries.GetSlackWebhookByID(ctx, uuidToPgtype(*action.SlackWebhookID))
	if err != nil {
		return nil, fmt.Errorf("webhook not found: %s", action.SlackWebhookID.String())
	}

	// Render message template
	message, err := e.renderTemplate(ctx, cfg.MessageTemplate, trigger, entity)
	if err != nil {
		return nil, fmt.Errorf("rendering template: %w", err)
	}

	// Determine channel
	channel := cfg.Channel
	if channel == "" && webhook.DefaultChannel.Valid {
		channel = webhook.DefaultChannel.String
	}

	// Build Slack payload
	payload := map[string]interface{}{
		"text": message,
	}
	if channel != "" {
		payload["channel"] = channel
	}

	// Add attachments if configured
	if cfg.IncludeCompanyLink && entity.Type == triggers.EntityTypeCompany {
		payload["attachments"] = []map[string]interface{}{
			{
				"fallback": fmt.Sprintf("View company: %s", entity.ID.String()),
				"actions": []map[string]interface{}{
					{
						"type": "button",
						"text": "View in Customer360",
						"url":  fmt.Sprintf("/companies/%s", entity.ID.String()),
					},
				},
			},
		}
	}

	// Send to Slack
	if err := e.sendToSlack(ctx, webhook.WebhookUrl, payload); err != nil {
		// Record error on webhook
		_ = e.queries.UpdateSlackWebhookError(ctx, db.UpdateSlackWebhookErrorParams{
			ID:               webhook.ID,
			LastErrorMessage: textToPgtype(err.Error()),
		})
		return nil, err
	}

	// Update last used
	_ = e.queries.UpdateSlackWebhookLastUsed(ctx, webhook.ID)

	return &triggers.ActionResult{
		ActionType: triggers.ActionTypeSlackMessage,
		Status:     triggers.ExecutionStatusSuccess,
		Response: map[string]interface{}{
			"webhook_id":   action.SlackWebhookID.String(),
			"webhook_name": webhook.Name,
			"channel":      channel,
		},
	}, nil
}

func (e *SlackExecutor) renderTemplate(
	ctx context.Context,
	templateStr string,
	trigger *triggers.Trigger,
	entity triggers.Entity,
) (string, error) {
	// Create template with trigger and entity data
	tmpl, err := template.New("message").Parse(templateStr)
	if err != nil {
		return "", fmt.Errorf("parsing template: %w", err)
	}

	data := map[string]interface{}{
		"trigger": map[string]interface{}{
			"name":        trigger.Name,
			"description": trigger.Description,
		},
		"entity": entity.Data,
	}

	// Add entity-specific shortcuts
	switch entity.Type {
	case triggers.EntityTypeCompany:
		data["company"] = entity.Data
	case triggers.EntityTypeOpportunity:
		data["opportunity"] = entity.Data
		// Also fetch and include company data for opportunity triggers
		if entity.CompanyID != nil {
			if companyData := e.fetchCompanyData(ctx, *entity.CompanyID); companyData != nil {
				data["company"] = companyData
			}
		}
	case triggers.EntityTypeInteraction:
		data["interaction"] = entity.Data
		// Enrich with severity/affect from interaction_chunks
		e.enrichInteractionWithChunkData(ctx, entity.ID, entity.Data)
		// Also fetch and include company data for interaction triggers
		if entity.CompanyID != nil {
			if companyData := e.fetchCompanyData(ctx, *entity.CompanyID); companyData != nil {
				data["company"] = companyData
			}
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		// If template execution fails, return the raw message
		// with variable placeholders replaced with basic values
		return e.fallbackRender(templateStr, entity.Data), nil
	}

	return buf.String(), nil
}

// fetchCompanyData fetches company data for template rendering
func (e *SlackExecutor) fetchCompanyData(ctx context.Context, companyID uuid.UUID) map[string]interface{} {
	company, err := e.queries.GetCompanyByID(ctx, uuidToPgtype(companyID))
	if err != nil {
		e.logger.Warn("failed to fetch company for template", "companyID", companyID, "error", err)
		return nil
	}

	data := make(map[string]interface{})
	data["id"] = companyID.String()
	if company.Name.Valid {
		data["name"] = company.Name.String
	}
	if company.LifecyclePhase.Valid {
		data["lifecycle_phase"] = company.LifecyclePhase.String
	}
	if company.CsmOwnerExternalID.Valid {
		data["csm_owner"] = company.CsmOwnerExternalID.String
	}
	if company.OwnerEmail.Valid {
		data["account_owner"] = company.OwnerEmail.String
	}
	if company.CseOwner.Valid {
		data["cse_owner"] = company.CseOwner.String
	}
	if company.AccountRating.Valid {
		data["account_rating"] = company.AccountRating.String
	}
	if company.Region.Valid {
		data["region"] = company.Region.String
	}

	return data
}

// enrichInteractionWithChunkData fetches max severity/affect from interaction_chunks
// and adds them to the interaction data map for template rendering
func (e *SlackExecutor) enrichInteractionWithChunkData(ctx context.Context, interactionID uuid.UUID, data map[string]interface{}) {
	result, err := e.queries.GetInteractionMaxSeverityAffect(ctx, uuidToPgtype(interactionID))
	if err != nil {
		e.logger.Warn("failed to fetch interaction chunk data", "interactionID", interactionID, "error", err)
		return
	}

	// Add severity data - MAX() returns interface{} so we need type assertion
	if result.MaxSeverityScore != nil {
		if score, ok := result.MaxSeverityScore.(float64); ok {
			data["severity"] = score
		} else if score, ok := result.MaxSeverityScore.(float32); ok {
			data["severity"] = float64(score)
		}
	}
	if result.MaxSeverityLabel.Valid {
		data["severity_label"] = result.MaxSeverityLabel.String
	}

	// Add affect data
	if result.MaxAffectStrength != nil {
		if strength, ok := result.MaxAffectStrength.(float64); ok {
			data["affect"] = strength
		} else if strength, ok := result.MaxAffectStrength.(float32); ok {
			data["affect"] = float64(strength)
		}
	}
	if result.MaxAffectLabel.Valid {
		data["affect_label"] = result.MaxAffectLabel.String
	}
}

func (e *SlackExecutor) fallbackRender(templateStr string, data map[string]interface{}) string {
	result := templateStr
	for key, value := range data {
		placeholder := fmt.Sprintf("{{.company.%s}}", key)
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
		placeholder = fmt.Sprintf("{{.entity.%s}}", key)
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
	}
	return result
}

func (e *SlackExecutor) sendToSlack(ctx context.Context, webhookURL string, payload map[string]interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("slack API error: %s - %s", resp.Status, string(bodyBytes))
	}

	return nil
}

// textToPgtype converts a string to pgtype.Text
func textToPgtype(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

// uuidToPgtype converts a uuid.UUID to pgtype.UUID
func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
