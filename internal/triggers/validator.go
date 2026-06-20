//go:build ignore
// +build ignore

// TODO: This file needs to be updated for the triggers redesign.
// It references types (EvaluationType, CooldownHours, FieldChangedTo, FieldChangedFrom)
// that are being removed/modified.

package triggers

import (
	"encoding/json"
	"fmt"
)

// ValidationError represents a validation error with context
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidationErrors represents multiple validation errors
type ValidationErrors []ValidationError

func (e ValidationErrors) Error() string {
	if len(e) == 0 {
		return ""
	}
	return fmt.Sprintf("validation failed: %d errors", len(e))
}

// Validator provides validation for trigger definitions
type Validator struct{}

// NewValidator creates a new validator
func NewValidator() *Validator {
	return &Validator{}
}

// ValidateTrigger validates a complete trigger definition
func (v *Validator) ValidateTrigger(t *Trigger) ValidationErrors {
	var errors ValidationErrors

	// Name validation
	if t.Name == "" {
		errors = append(errors, ValidationError{Field: "name", Message: "name is required"})
	} else if len(t.Name) > 255 {
		errors = append(errors, ValidationError{Field: "name", Message: "name must be 255 characters or less"})
	}

	// Entity type validation
	if !v.isValidEntityType(t.EntityType) {
		errors = append(errors, ValidationError{Field: "entityType", Message: "must be company, opportunity, or interaction"})
	}

	// Scope validation
	if !v.isValidScope(t.Scope) {
		errors = append(errors, ValidationError{Field: "scope", Message: "must be personal, team, or organization"})
	}

	// Evaluation type validation
	if !v.isValidEvaluationType(t.EvaluationType) {
		errors = append(errors, ValidationError{Field: "evaluationType", Message: "must be scheduled or event_driven"})
	}

	// Cooldown validation
	if t.CooldownHours < 0 || t.CooldownHours > 720 {
		errors = append(errors, ValidationError{Field: "cooldownHours", Message: "must be between 0 and 720 (30 days)"})
	}

	// Conditions validation
	if len(t.Conditions) == 0 {
		errors = append(errors, ValidationError{Field: "conditions", Message: "at least one condition is required"})
	} else {
		for i, cond := range t.Conditions {
			condErrors := v.ValidateCondition(&cond)
			for _, e := range condErrors {
				e.Field = fmt.Sprintf("conditions[%d].%s", i, e.Field)
				errors = append(errors, e)
			}
		}
	}

	// Actions validation
	if len(t.Actions) == 0 {
		errors = append(errors, ValidationError{Field: "actions", Message: "at least one action is required"})
	} else {
		for i, action := range t.Actions {
			actionErrors := v.ValidateAction(&action)
			for _, e := range actionErrors {
				e.Field = fmt.Sprintf("actions[%d].%s", i, e.Field)
				errors = append(errors, e)
			}
		}
	}

	return errors
}

// ValidateCondition validates a single condition
func (v *Validator) ValidateCondition(c *Condition) ValidationErrors {
	var errors ValidationErrors

	if !v.isValidConditionType(c.Type) {
		errors = append(errors, ValidationError{Field: "type", Message: "invalid condition type"})
		return errors
	}

	// Validate config based on condition type
	switch c.Type {
	case ConditionTypeAnd, ConditionTypeOr:
		if len(c.Children) < 2 {
			errors = append(errors, ValidationError{Field: "children", Message: "and/or conditions require at least 2 children"})
		}
	case ConditionTypeTimeBeforeDate, ConditionTypeTimeAfterDate:
		configErrors := v.validateTimeBeforeDateConfig(c.Config)
		errors = append(errors, configErrors...)
	case ConditionTypeTimeInStage:
		configErrors := v.validateTimeInStageConfig(c.Config)
		errors = append(errors, configErrors...)
	case ConditionTypeSentimentThreshold:
		configErrors := v.validateThresholdConfig(c.Config, -1.0, 1.0)
		errors = append(errors, configErrors...)
	case ConditionTypeSeverityThreshold, ConditionTypeAffectThreshold:
		configErrors := v.validateThresholdConfig(c.Config, 0.0, 1.0)
		errors = append(errors, configErrors...)
	case ConditionTypeFieldEquals:
		configErrors := v.validateFieldEqualsConfig(c.Config)
		errors = append(errors, configErrors...)
	case ConditionTypeFieldChangedTo:
		configErrors := v.validateFieldChangedToConfig(c.Config)
		errors = append(errors, configErrors...)
	case ConditionTypeFieldChangedFrom:
		configErrors := v.validateFieldChangedFromConfig(c.Config)
		errors = append(errors, configErrors...)
	}

	return errors
}

// ValidateAction validates a single action
func (v *Validator) ValidateAction(a *Action) ValidationErrors {
	var errors ValidationErrors

	if !v.isValidActionType(a.Type) {
		errors = append(errors, ValidationError{Field: "type", Message: "invalid action type"})
		return errors
	}

	// Validate config based on action type
	switch a.Type {
	case ActionTypeSlackMessage:
		configErrors := v.validateSlackMessageConfig(a.Config)
		errors = append(errors, configErrors...)
	case ActionTypeFieldMutation:
		configErrors := v.validateFieldMutationConfig(a.Config)
		errors = append(errors, configErrors...)
	case ActionTypeAgentInvocation:
		configErrors := v.validateAgentInvocationConfig(a.Config)
		errors = append(errors, configErrors...)
	}

	return errors
}

// Validation helpers

func (v *Validator) isValidEntityType(t EntityType) bool {
	switch t {
	case EntityTypeCompany, EntityTypeOpportunity, EntityTypeInteraction:
		return true
	}
	return false
}

func (v *Validator) isValidScope(s Scope) bool {
	switch s {
	case ScopePersonal, ScopeTeam, ScopeOrganization:
		return true
	}
	return false
}

func (v *Validator) isValidEvaluationType(t EvaluationType) bool {
	switch t {
	case EvaluationTypeScheduled, EvaluationTypeEventDriven:
		return true
	}
	return false
}

func (v *Validator) isValidConditionType(t ConditionType) bool {
	switch t {
	case ConditionTypeAnd, ConditionTypeOr,
		ConditionTypeTimeBeforeDate, ConditionTypeTimeAfterDate, ConditionTypeTimeInStage,
		ConditionTypeSentimentThreshold, ConditionTypeSeverityThreshold, ConditionTypeAffectThreshold,
		ConditionTypeFieldEquals, ConditionTypeFieldChangedTo, ConditionTypeFieldChangedFrom:
		return true
	}
	return false
}

func (v *Validator) isValidActionType(t ActionType) bool {
	switch t {
	case ActionTypeSlackMessage, ActionTypeFieldMutation, ActionTypeAgentInvocation:
		return true
	}
	return false
}

func (v *Validator) validateTimeBeforeDateConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg TimeBeforeDateConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.Field == "" {
		errors = append(errors, ValidationError{Field: "config.field", Message: "field is required"})
	}
	if cfg.Days <= 0 {
		errors = append(errors, ValidationError{Field: "config.days", Message: "days must be greater than 0"})
	}
	if cfg.EntityType == "" {
		errors = append(errors, ValidationError{Field: "config.entity_type", Message: "entity_type is required"})
	}
	return errors
}

func (v *Validator) validateTimeInStageConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg TimeInStageConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.StageField == "" {
		errors = append(errors, ValidationError{Field: "config.stage_field", Message: "stage_field is required"})
	}
	if cfg.StageValue == "" {
		errors = append(errors, ValidationError{Field: "config.stage_value", Message: "stage_value is required"})
	}
	if cfg.DaysThreshold <= 0 {
		errors = append(errors, ValidationError{Field: "config.days_threshold", Message: "days_threshold must be greater than 0"})
	}
	return errors
}

func (v *Validator) validateThresholdConfig(config json.RawMessage, minVal, maxVal float64) ValidationErrors {
	var errors ValidationErrors
	var cfg ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	validOperators := map[string]bool{"lte": true, "gte": true, "lt": true, "gt": true, "eq": true}
	if !validOperators[cfg.Operator] {
		errors = append(errors, ValidationError{Field: "config.operator", Message: "must be one of: lte, gte, lt, gt, eq"})
	}
	if cfg.Value < minVal || cfg.Value > maxVal {
		errors = append(errors, ValidationError{Field: "config.value", Message: fmt.Sprintf("must be between %.1f and %.1f", minVal, maxVal)})
	}
	return errors
}

func (v *Validator) validateFieldEqualsConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.Field == "" {
		errors = append(errors, ValidationError{Field: "config.field", Message: "field is required"})
	}
	return errors
}

func (v *Validator) validateFieldChangedToConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg FieldChangedToConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.Field == "" {
		errors = append(errors, ValidationError{Field: "config.field", Message: "field is required"})
	}
	return errors
}

func (v *Validator) validateFieldChangedFromConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg FieldChangedFromConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.Field == "" {
		errors = append(errors, ValidationError{Field: "config.field", Message: "field is required"})
	}
	return errors
}

func (v *Validator) validateSlackMessageConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg SlackMessageConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.WebhookName == "" {
		errors = append(errors, ValidationError{Field: "config.webhook_name", Message: "webhook_name is required"})
	}
	if cfg.MessageTemplate == "" {
		errors = append(errors, ValidationError{Field: "config.message_template", Message: "message_template is required"})
	}
	return errors
}

func (v *Validator) validateFieldMutationConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg FieldMutationConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.EntityType == "" {
		errors = append(errors, ValidationError{Field: "config.entity_type", Message: "entity_type is required"})
	}
	if cfg.Field == "" {
		errors = append(errors, ValidationError{Field: "config.field", Message: "field is required"})
	}
	return errors
}

func (v *Validator) validateAgentInvocationConfig(config json.RawMessage) ValidationErrors {
	var errors ValidationErrors
	var cfg AgentInvocationConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		errors = append(errors, ValidationError{Field: "config", Message: "invalid config format"})
		return errors
	}
	if cfg.AgentName == "" {
		errors = append(errors, ValidationError{Field: "config.agent_name", Message: "agent_name is required"})
	}
	return errors
}
