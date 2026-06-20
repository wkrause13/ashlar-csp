// Package triggers implements the event trigger system for Customer360.
// It provides configurable automation rules based on time-based conditions,
// sentiment thresholds, or field changes, with actions including Slack
// notifications, field mutations, and agent invocations.
package triggers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// EntityType represents the type of entity a trigger watches
type EntityType string

const (
	EntityTypeCompany     EntityType = "company"
	EntityTypeOpportunity EntityType = "opportunity"
	EntityTypeInteraction EntityType = "interaction"
)

// Scope represents the visibility of a trigger
type Scope string

const (
	ScopePersonal     Scope = "personal"
	ScopeTeam         Scope = "team"
	ScopeOrganization Scope = "organization"
)

// TriggerStatus represents the current status of a trigger
type TriggerStatus string

const (
	TriggerStatusActive   TriggerStatus = "active"
	TriggerStatusError    TriggerStatus = "error"
	TriggerStatusDisabled TriggerStatus = "disabled"
)

// ExecutionStatus represents the result of a trigger execution
type ExecutionStatus string

const (
	ExecutionStatusSuccess ExecutionStatus = "success"
	ExecutionStatusPartial ExecutionStatus = "partial"
	ExecutionStatusFailed  ExecutionStatus = "failed"
)

// ConditionType represents the type of condition
type ConditionType string

const (
	// Group types
	ConditionTypeAnd ConditionType = "and"
	ConditionTypeOr  ConditionType = "or"

	// Time-based conditions
	ConditionTypeTimeBeforeDate ConditionType = "time_before_date"
	ConditionTypeTimeAfterDate  ConditionType = "time_after_date"
	ConditionTypeTimeInStage    ConditionType = "time_in_stage"

	// Sentiment conditions
	ConditionTypeSentimentThreshold ConditionType = "sentiment_threshold"
	ConditionTypeSeverityThreshold  ConditionType = "severity_threshold"
	ConditionTypeAffectThreshold    ConditionType = "affect_threshold"

	// Field conditions
	ConditionTypeFieldEquals     ConditionType = "field_equals"
	ConditionTypeFieldNotEquals  ConditionType = "field_not_equals"
	ConditionTypeFieldComparison ConditionType = "field_comparison"

	// Churn risk conditions
	ConditionTypeChurnRiskThreshold ConditionType = "churn_risk_threshold"
)

// ActionType represents the type of action
type ActionType string

const (
	ActionTypeSlackMessage    ActionType = "slack_message"
	ActionTypeFieldMutation   ActionType = "field_mutation"
	ActionTypeAgentInvocation ActionType = "agent_invocation"
)

// Trigger represents a complete trigger definition
type Trigger struct {
	ID                      uuid.UUID     `json:"id"`
	Name                    string        `json:"name"`
	Description             string        `json:"description,omitempty"`
	CreatedByUserID         uuid.UUID     `json:"createdByUserId"`
	Scope                   Scope         `json:"scope"`
	EntityType              EntityType    `json:"entityType"`
	ScheduleIntervalMinutes int           `json:"scheduleIntervalMinutes"`
	MaxFiresPerHour         int           `json:"maxFiresPerHour"`
	IsEnabled               bool          `json:"isEnabled"`
	Status                  TriggerStatus `json:"status"`
	StatusMessage           string        `json:"statusMessage,omitempty"`
	CreatedAt               time.Time     `json:"createdAt"`
	UpdatedAt               time.Time     `json:"updatedAt"`
	LastEvaluatedAt         *time.Time    `json:"lastEvaluatedAt,omitempty"`
	LastFiredAt             *time.Time    `json:"lastFiredAt,omitempty"`

	// Related data (populated when needed)
	Conditions []Condition `json:"conditions,omitempty"`
	Actions    []Action    `json:"actions,omitempty"`
}

// Condition represents a trigger condition
type Condition struct {
	ID                uuid.UUID       `json:"id"`
	TriggerID         uuid.UUID       `json:"triggerId"`
	ParentConditionID *uuid.UUID      `json:"parentConditionId,omitempty"`
	Position          int             `json:"position"`
	Type              ConditionType   `json:"type"`
	Config            json.RawMessage `json:"config"`
	SQLFragment       string          `json:"sqlFragment,omitempty"`
	SQLParams         json.RawMessage `json:"sqlParams,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`

	// Tree structure (populated when needed)
	Children []Condition `json:"children,omitempty"`
}

// Action represents a trigger action
type Action struct {
	ID             uuid.UUID       `json:"id"`
	TriggerID      uuid.UUID       `json:"triggerId"`
	Position       int             `json:"position"`
	Type           ActionType      `json:"type"`
	Config         json.RawMessage `json:"config"`
	SlackWebhookID *uuid.UUID      `json:"slackWebhookId,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// Execution represents a trigger execution record
type Execution struct {
	ID                uuid.UUID              `json:"id"`
	TriggerID         uuid.UUID              `json:"triggerId"`
	EntityType        EntityType             `json:"entityType"`
	EntityID          uuid.UUID              `json:"entityId"`
	EntitySnapshot    map[string]interface{} `json:"entitySnapshot,omitempty"`
	ExecutedAt        time.Time              `json:"executedAt"`
	Status            ExecutionStatus        `json:"status"`
	ActionResults     []ActionResult         `json:"actionResults"`
	ErrorMessage      string                 `json:"errorMessage,omitempty"`
	ChainDepth        int                    `json:"chainDepth"`
	ParentExecutionID *uuid.UUID             `json:"parentExecutionId,omitempty"`
}

// ActionResult represents the result of a single action execution
type ActionResult struct {
	ActionID     uuid.UUID              `json:"actionId"`
	ActionType   ActionType             `json:"actionType"`
	Status       ExecutionStatus        `json:"status"`
	Response     map[string]interface{} `json:"response,omitempty"`
	ErrorMessage string                 `json:"errorMessage,omitempty"`
}

// EntityState tracks whether a trigger's conditions match for a specific entity
type EntityState struct {
	TriggerID         uuid.UUID `json:"triggerId"`
	EntityID          uuid.UUID `json:"entityId"`
	ConditionsMatched bool      `json:"conditionsMatched"`
	StateChangedAt    time.Time `json:"stateChangedAt"`
	LastEvaluatedAt   time.Time `json:"lastEvaluatedAt"`
}

// ActionRetry tracks a failed action pending retry
type ActionRetry struct {
	ID                  uuid.UUID       `json:"id"`
	TriggerID           uuid.UUID       `json:"triggerId"`
	ActionID            uuid.UUID       `json:"actionId"`
	EntityType          EntityType      `json:"entityType"`
	EntityID            uuid.UUID       `json:"entityId"`
	EntitySnapshot      json.RawMessage `json:"entitySnapshot,omitempty"`
	AttemptCount        int             `json:"attemptCount"`
	MaxAttempts         int             `json:"maxAttempts"`
	NextRetryAt         time.Time       `json:"nextRetryAt"`
	LastError           string          `json:"lastError,omitempty"`
	OriginalExecutionID *uuid.UUID      `json:"originalExecutionId,omitempty"`
	CreatedAt           time.Time       `json:"createdAt"`
}

// Entity represents a generic entity that triggers can match
type Entity struct {
	ID        uuid.UUID
	Type      EntityType
	Data      map[string]interface{}
	CompanyID *uuid.UUID // For non-company entities
}

// EvaluationContext provides context for condition evaluation
type EvaluationContext struct {
	Entity       Entity
	TriggerID    uuid.UUID
	ChainDepth   int
	ParentExecID *uuid.UUID
}

// ConditionEvaluator is the interface for evaluating conditions
type ConditionEvaluator interface {
	// Evaluate returns true if the condition matches the entity
	Evaluate(ctx context.Context, entity Entity, config json.RawMessage) (bool, error)

	// Type returns the condition type this evaluator handles
	Type() ConditionType
}

// ActionExecutor is the interface for executing actions
type ActionExecutor interface {
	// Execute performs the action and returns the result
	// The action parameter provides access to action-specific fields like SlackWebhookID
	Execute(ctx context.Context, trigger *Trigger, entity Entity, action Action) (*ActionResult, error)

	// Type returns the action type this executor handles
	Type() ActionType
}

// Condition config types for JSON parsing

// TimeBeforeDateConfig represents config for time_before_date condition
type TimeBeforeDateConfig struct {
	Field      string `json:"field"`
	Days       int    `json:"days"`
	EntityType string `json:"entity_type"`
}

// TimeAfterDateConfig represents config for time_after_date condition
type TimeAfterDateConfig struct {
	Field      string `json:"field"`
	Days       int    `json:"days"`
	EntityType string `json:"entity_type"`
}

// TimeInStageConfig represents config for time_in_stage condition
type TimeInStageConfig struct {
	StageField    string `json:"stage_field"`
	StageValue    string `json:"stage_value"`
	DaysThreshold int    `json:"days_threshold"`
}

// ThresholdConfig represents config for sentiment/severity/affect threshold conditions
type ThresholdConfig struct {
	Operator string  `json:"operator"` // lte, gte, lt, gt, eq
	Value    float64 `json:"value"`
}

// FieldEqualsConfig represents config for field_equals condition
type FieldEqualsConfig struct {
	Field string      `json:"field"`
	Value interface{} `json:"value"`
}

// FieldNotEqualsConfig represents config for field_not_equals condition
type FieldNotEqualsConfig struct {
	Field string      `json:"field"`
	Value interface{} `json:"value"`
}

// FieldComparisonConfig represents config for field_comparison condition
// Supports numeric comparisons with operators: gt, gte, lt, lte, eq
type FieldComparisonConfig struct {
	Field    string  `json:"field"`
	Operator string  `json:"operator"` // gt, gte, lt, lte, eq
	Value    float64 `json:"value"`
}

// Action config types for JSON parsing

// SlackMessageConfig represents config for slack_message action
type SlackMessageConfig struct {
	WebhookName        string `json:"webhook_name"`
	Channel            string `json:"channel,omitempty"`
	MessageTemplate    string `json:"message_template"`
	IncludeCompanyLink bool   `json:"include_company_link,omitempty"`
}

// FieldMutationConfig represents config for field_mutation action
type FieldMutationConfig struct {
	EntityType string      `json:"entity_type"`
	Field      string      `json:"field"`
	Value      interface{} `json:"value"`
}

// AgentInvocationConfig represents config for agent_invocation action
type AgentInvocationConfig struct {
	AgentName  string                 `json:"agent_name"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}
