package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/triggers"
)

// FieldMutationExecutor executes field mutation actions
// This allows triggers to automatically update field values on entities
type FieldMutationExecutor struct {
	pool    *pgxpool.Pool
	queries db.Querier
	logger  *slog.Logger
}

// NewFieldMutationExecutor creates a new field mutation executor
func NewFieldMutationExecutor(pool *pgxpool.Pool, queries db.Querier, logger *slog.Logger) *FieldMutationExecutor {
	return &FieldMutationExecutor{
		pool:    pool,
		queries: queries,
		logger:  logger,
	}
}

// Type returns the action type
func (e *FieldMutationExecutor) Type() triggers.ActionType {
	return triggers.ActionTypeFieldMutation
}

// Execute performs a field mutation on the target entity
func (e *FieldMutationExecutor) Execute(
	ctx context.Context,
	trigger *triggers.Trigger,
	entity triggers.Entity,
	action triggers.Action,
) (*triggers.ActionResult, error) {
	var cfg triggers.FieldMutationConfig
	if err := json.Unmarshal(action.Config, &cfg); err != nil {
		return nil, fmt.Errorf("parsing field_mutation config: %w", err)
	}

	// Validate configuration
	if cfg.Field == "" {
		return nil, fmt.Errorf("field name is required for field_mutation action")
	}

	// Determine target entity type
	targetEntityType := triggers.EntityType(cfg.EntityType)
	if targetEntityType == "" {
		targetEntityType = entity.Type // Default to the matched entity's type
	}

	// Get the current value for change tracking
	var oldValue interface{}
	if current, ok := entity.Data[cfg.Field]; ok {
		oldValue = current
	}

	// Perform the mutation based on entity type
	var err error
	switch targetEntityType {
	case triggers.EntityTypeCompany:
		err = e.mutateCompanyField(ctx, entity, cfg.Field, cfg.Value, trigger)
	case triggers.EntityTypeOpportunity:
		err = e.mutateOpportunityField(ctx, entity, cfg.Field, cfg.Value, trigger)
	default:
		return nil, fmt.Errorf("unsupported entity type for field mutation: %s", targetEntityType)
	}

	if err != nil {
		return &triggers.ActionResult{
			ActionType:   triggers.ActionTypeFieldMutation,
			Status:       triggers.ExecutionStatusFailed,
			ErrorMessage: err.Error(),
		}, nil
	}

	// Record the field change in history
	if err := e.recordFieldChange(ctx, string(targetEntityType), entity.ID, cfg.Field, oldValue, cfg.Value, trigger); err != nil {
		e.logger.Warn("failed to record field change history",
			"entityID", entity.ID,
			"field", cfg.Field,
			"error", err,
		)
		// Don't fail the action for history recording failure
	}

	e.logger.Info("field mutation executed",
		"triggerID", trigger.ID,
		"triggerName", trigger.Name,
		"entityType", targetEntityType,
		"entityID", entity.ID,
		"field", cfg.Field,
		"oldValue", oldValue,
		"newValue", cfg.Value,
	)

	return &triggers.ActionResult{
		ActionType: triggers.ActionTypeFieldMutation,
		Status:     triggers.ExecutionStatusSuccess,
		Response: map[string]interface{}{
			"entity_type": string(targetEntityType),
			"entity_id":   entity.ID.String(),
			"field":       cfg.Field,
			"old_value":   oldValue,
			"new_value":   cfg.Value,
		},
	}, nil
}

// mutateCompanyField updates a field on a company entity
func (e *FieldMutationExecutor) mutateCompanyField(
	ctx context.Context,
	entity triggers.Entity,
	field string,
	value interface{},
	trigger *triggers.Trigger,
) error {
	// Use raw SQL for flexible field updates
	// This allows updating any field without needing specific update functions for each
	valueStr := fmt.Sprintf("%v", value)

	query := fmt.Sprintf(
		`UPDATE companies SET %s = $1, updated_at = NOW() WHERE id = $2`,
		sanitizeFieldName(field),
	)

	_, err := e.pool.Exec(ctx, query, valueStr, entity.ID)
	if err != nil {
		return fmt.Errorf("updating company field %s: %w", field, err)
	}

	return nil
}

// mutateOpportunityField updates a field on an opportunity entity
func (e *FieldMutationExecutor) mutateOpportunityField(
	ctx context.Context,
	entity triggers.Entity,
	field string,
	value interface{},
	trigger *triggers.Trigger,
) error {
	valueStr := fmt.Sprintf("%v", value)

	query := fmt.Sprintf(
		`UPDATE opportunities SET %s = $1, updated_at = NOW() WHERE id = $2`,
		sanitizeFieldName(field),
	)

	_, err := e.pool.Exec(ctx, query, valueStr, entity.ID)
	if err != nil {
		return fmt.Errorf("updating opportunity field %s: %w", field, err)
	}

	return nil
}

// recordFieldChange records the field change in the history table
func (e *FieldMutationExecutor) recordFieldChange(
	ctx context.Context,
	entityType string,
	entityID triggers.EntityID,
	field string,
	oldValue interface{},
	newValue interface{},
	trigger *triggers.Trigger,
) error {
	oldJSON, _ := json.Marshal(oldValue)
	newJSON, _ := json.Marshal(newValue)

	_, err := e.queries.RecordFieldChange(ctx, db.RecordFieldChangeParams{
		EntityType:      entityType,
		EntityID:        triggers.UUIDToPgtype(entityID),
		FieldName:       field,
		OldValue:        oldJSON,
		NewValue:        newJSON,
		ChangedByUserID: triggers.UUIDToPgtypeOptional(&trigger.CreatedByUserID),
		ChangeSource:    "trigger",
	})

	return err
}

// sanitizeFieldName ensures the field name is safe for SQL
// Only allows alphanumeric characters and underscores
func sanitizeFieldName(field string) string {
	result := make([]byte, 0, len(field))
	for i := 0; i < len(field); i++ {
		c := field[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			result = append(result, c)
		}
	}
	return string(result)
}
