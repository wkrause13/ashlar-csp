package triggers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// validFieldName checks that a field name is a valid SQL identifier to prevent injection.
// Only allows alphanumeric characters and underscores, starting with a letter or underscore.
var validFieldNameRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func isValidFieldName(name string) bool {
	return validFieldNameRegex.MatchString(name)
}

// QueryBuilder converts condition trees to SQL WHERE clauses.
// This is the core of the SQL-first trigger evaluation system.
type QueryBuilder struct {
	entityType EntityType
}

// NewQueryBuilder creates a new QueryBuilder for the specified entity type.
func NewQueryBuilder(entityType EntityType) *QueryBuilder {
	return &QueryBuilder{
		entityType: entityType,
	}
}

// BuildCondition converts a condition to a SQL fragment with parameters.
// paramOffset is the starting $N parameter number (1-indexed).
// Returns the SQL fragment, parameters slice, and any error.
func (qb *QueryBuilder) BuildCondition(cond *Condition, paramOffset int) (string, []interface{}, error) {
	return qb.buildConditionInternal(cond, paramOffset)
}

func (qb *QueryBuilder) buildConditionInternal(cond *Condition, paramOffset int) (string, []interface{}, error) {
	switch cond.Type {
	case ConditionTypeAnd:
		return qb.buildGroupCondition(cond.Children, "AND", paramOffset)
	case ConditionTypeOr:
		return qb.buildGroupCondition(cond.Children, "OR", paramOffset)
	case ConditionTypeFieldEquals:
		return qb.buildFieldEquals(cond.Config, paramOffset)
	case ConditionTypeFieldNotEquals:
		return qb.buildFieldNotEquals(cond.Config, paramOffset)
	case ConditionTypeFieldComparison:
		return qb.buildFieldComparison(cond.Config, paramOffset)
	case ConditionTypeTimeBeforeDate:
		return qb.buildTimeBeforeDate(cond.Config)
	case ConditionTypeTimeAfterDate:
		return qb.buildTimeAfterDate(cond.Config)
	case ConditionTypeTimeInStage:
		return qb.buildTimeInStage(cond.Config, paramOffset)
	case ConditionTypeSentimentThreshold:
		return qb.buildSentimentThreshold(cond.Config, paramOffset)
	case ConditionTypeSeverityThreshold:
		return qb.buildSeverityThreshold(cond.Config, paramOffset)
	case ConditionTypeAffectThreshold:
		return qb.buildAffectThreshold(cond.Config, paramOffset)
	default:
		return "", nil, fmt.Errorf("unsupported condition type: %s", cond.Type)
	}
}

// buildGroupCondition builds AND/OR groups with nested conditions.
func (qb *QueryBuilder) buildGroupCondition(children []Condition, operator string, paramOffset int) (string, []interface{}, error) {
	if len(children) == 0 {
		return "", nil, fmt.Errorf("%s condition has no children", operator)
	}

	var fragments []string
	var allParams []interface{}
	currentOffset := paramOffset

	for i := range children {
		fragment, params, err := qb.buildConditionInternal(&children[i], currentOffset)
		if err != nil {
			return "", nil, fmt.Errorf("building child %d: %w", i, err)
		}
		fragments = append(fragments, fragment)
		allParams = append(allParams, params...)
		currentOffset += len(params)
	}

	result := "(" + strings.Join(fragments, " "+operator+" ") + ")"
	return result, allParams, nil
}

// buildFieldEquals generates: column = $N
func (qb *QueryBuilder) buildFieldEquals(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing field_equals config: %w", err)
	}

	if cfg.Field == "" {
		return "", nil, fmt.Errorf("field_equals: field is required")
	}
	if !isValidFieldName(cfg.Field) {
		return "", nil, fmt.Errorf("field_equals: invalid field name %q", cfg.Field)
	}

	fragment := fmt.Sprintf("%s = $%d", cfg.Field, paramOffset)
	return fragment, []interface{}{cfg.Value}, nil
}

// buildFieldNotEquals generates: column != $N
func (qb *QueryBuilder) buildFieldNotEquals(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing field_not_equals config: %w", err)
	}

	if cfg.Field == "" {
		return "", nil, fmt.Errorf("field_not_equals: field is required")
	}
	if !isValidFieldName(cfg.Field) {
		return "", nil, fmt.Errorf("field_not_equals: invalid field name %q", cfg.Field)
	}

	fragment := fmt.Sprintf("%s != $%d", cfg.Field, paramOffset)
	return fragment, []interface{}{cfg.Value}, nil
}

// buildFieldComparison generates: column <op> $N where <op> is >, >=, <, <=, or =
func (qb *QueryBuilder) buildFieldComparison(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg FieldComparisonConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing field_comparison config: %w", err)
	}

	if cfg.Field == "" {
		return "", nil, fmt.Errorf("field_comparison: field is required")
	}
	if !isValidFieldName(cfg.Field) {
		return "", nil, fmt.Errorf("field_comparison: invalid field name %q", cfg.Field)
	}

	op, err := operatorToSQL(cfg.Operator)
	if err != nil {
		return "", nil, fmt.Errorf("field_comparison: %w", err)
	}

	fragment := fmt.Sprintf("%s %s $%d", cfg.Field, op, paramOffset)
	return fragment, []interface{}{cfg.Value}, nil
}

// buildTimeBeforeDate generates: (column <= NOW() + INTERVAL 'N days' AND column > NOW())
// This matches records where the date field is coming up within N days but hasn't passed.
func (qb *QueryBuilder) buildTimeBeforeDate(config json.RawMessage) (string, []interface{}, error) {
	var cfg TimeBeforeDateConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing time_before_date config: %w", err)
	}

	if cfg.Field == "" {
		return "", nil, fmt.Errorf("time_before_date: field is required")
	}
	if !isValidFieldName(cfg.Field) {
		return "", nil, fmt.Errorf("time_before_date: invalid field name %q", cfg.Field)
	}
	if cfg.Days < 0 {
		return "", nil, fmt.Errorf("time_before_date: days must be non-negative, got %d", cfg.Days)
	}

	// Date is within N days from now AND hasn't passed yet
	fragment := fmt.Sprintf("(%s <= NOW() + INTERVAL '%d days' AND %s > NOW())",
		cfg.Field, cfg.Days, cfg.Field)
	return fragment, nil, nil
}

// buildTimeAfterDate generates: column <= NOW() - INTERVAL 'N days'
// This matches records where the date field is more than N days in the past.
func (qb *QueryBuilder) buildTimeAfterDate(config json.RawMessage) (string, []interface{}, error) {
	var cfg TimeAfterDateConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing time_after_date config: %w", err)
	}

	if cfg.Field == "" {
		return "", nil, fmt.Errorf("time_after_date: field is required")
	}
	if !isValidFieldName(cfg.Field) {
		return "", nil, fmt.Errorf("time_after_date: invalid field name %q", cfg.Field)
	}
	if cfg.Days < 0 {
		return "", nil, fmt.Errorf("time_after_date: days must be non-negative, got %d", cfg.Days)
	}

	// Date is more than N days ago
	fragment := fmt.Sprintf("%s <= NOW() - INTERVAL '%d days'", cfg.Field, cfg.Days)
	return fragment, nil, nil
}

// buildTimeInStage generates: (stage_field = $N AND updated_at <= NOW() - INTERVAL 'M days')
// This matches records that have been in a specific stage for more than M days.
func (qb *QueryBuilder) buildTimeInStage(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg TimeInStageConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing time_in_stage config: %w", err)
	}

	if cfg.StageField == "" {
		return "", nil, fmt.Errorf("time_in_stage: stage_field is required")
	}
	if !isValidFieldName(cfg.StageField) {
		return "", nil, fmt.Errorf("time_in_stage: invalid stage_field name %q", cfg.StageField)
	}
	if cfg.DaysThreshold < 0 {
		return "", nil, fmt.Errorf("time_in_stage: days_threshold must be non-negative, got %d", cfg.DaysThreshold)
	}

	// Stage equals value AND updated_at is more than N days ago
	fragment := fmt.Sprintf("(%s = $%d AND updated_at <= NOW() - INTERVAL '%d days')",
		cfg.StageField, paramOffset, cfg.DaysThreshold)
	return fragment, []interface{}{cfg.StageValue}, nil
}

// buildSentimentThreshold generates a condition for sentiment threshold.
// For interaction triggers: direct column comparison on the interaction row.
// For company triggers: EXISTS subquery checking recent interactions.
func (qb *QueryBuilder) buildSentimentThreshold(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing sentiment_threshold config: %w", err)
	}

	op, err := operatorToSQL(cfg.Operator)
	if err != nil {
		return "", nil, err
	}

	var fragment string
	if qb.entityType == EntityTypeInteraction {
		// For interaction triggers: direct comparison on the interaction row
		// Explicit NULL check for defensive programming (matches severity/affect pattern)
		fragment = fmt.Sprintf("(sentiment IS NOT NULL AND sentiment %s $%d)", op, paramOffset)
	} else {
		// For company triggers: EXISTS subquery for recent interactions
		fragment = fmt.Sprintf(
			"EXISTS (SELECT 1 FROM interactions WHERE company_id = c.id AND sentiment IS NOT NULL AND sentiment %s $%d AND occurred_at >= NOW() - INTERVAL '30 days')",
			op, paramOffset)
	}
	return fragment, []interface{}{cfg.Value}, nil
}

// buildSeverityThreshold generates a condition for severity threshold.
// Queries interaction_chunks for severity_score (the actual data source).
// For interaction triggers: EXISTS subquery on chunks for this interaction.
// For company triggers: EXISTS subquery checking recent interaction chunks.
func (qb *QueryBuilder) buildSeverityThreshold(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing severity_threshold config: %w", err)
	}

	op, err := operatorToSQL(cfg.Operator)
	if err != nil {
		return "", nil, err
	}

	var fragment string
	if qb.entityType == EntityTypeInteraction {
		// For interaction triggers: check if any chunk has severity matching threshold
		fragment = fmt.Sprintf(
			"EXISTS (SELECT 1 FROM interaction_chunks ic WHERE ic.interaction_id = i.id AND ic.severity_score IS NOT NULL AND ic.severity_score %s $%d)",
			op, paramOffset)
	} else {
		// For company triggers: EXISTS subquery for recent interaction chunks
		fragment = fmt.Sprintf(
			"EXISTS (SELECT 1 FROM interaction_chunks ic JOIN interactions i ON ic.interaction_id = i.id WHERE i.company_id = c.id AND ic.severity_score IS NOT NULL AND ic.severity_score %s $%d AND i.occurred_at >= NOW() - INTERVAL '30 days')",
			op, paramOffset)
	}
	return fragment, []interface{}{cfg.Value}, nil
}

// buildAffectThreshold generates a condition for affect threshold.
// Queries interaction_chunks for affect_strength (the actual data source).
// For interaction triggers: EXISTS subquery on chunks for this interaction.
// For company triggers: EXISTS subquery checking recent interaction chunks.
func (qb *QueryBuilder) buildAffectThreshold(config json.RawMessage, paramOffset int) (string, []interface{}, error) {
	var cfg ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", nil, fmt.Errorf("parsing affect_threshold config: %w", err)
	}

	op, err := operatorToSQL(cfg.Operator)
	if err != nil {
		return "", nil, err
	}

	var fragment string
	if qb.entityType == EntityTypeInteraction {
		// For interaction triggers: check if any chunk has affect matching threshold
		fragment = fmt.Sprintf(
			"EXISTS (SELECT 1 FROM interaction_chunks ic WHERE ic.interaction_id = i.id AND ic.affect_strength IS NOT NULL AND ic.affect_strength %s $%d)",
			op, paramOffset)
	} else {
		// For company triggers: EXISTS subquery for recent interaction chunks
		fragment = fmt.Sprintf(
			"EXISTS (SELECT 1 FROM interaction_chunks ic JOIN interactions i ON ic.interaction_id = i.id WHERE i.company_id = c.id AND ic.affect_strength IS NOT NULL AND ic.affect_strength %s $%d AND i.occurred_at >= NOW() - INTERVAL '30 days')",
			op, paramOffset)
	}
	return fragment, []interface{}{cfg.Value}, nil
}

// operatorToSQL converts a threshold operator string to SQL operator.
func operatorToSQL(op string) (string, error) {
	switch op {
	case "lte":
		return "<=", nil
	case "gte":
		return ">=", nil
	case "lt":
		return "<", nil
	case "gt":
		return ">", nil
	case "eq":
		return "=", nil
	default:
		return "", fmt.Errorf("unsupported operator: %s", op)
	}
}

// InteractionLookbackMinutes defines how far back to search for new interactions.
// This should be slightly longer than the scheduler interval to account for
// processing delays. Interactions are immutable once sentiment is set, so we
// only need to catch newly-processed ones.
const InteractionLookbackMinutes = 15

// BuildQuery generates a complete SELECT query for finding matching entities.
// It includes the condition WHERE clause and entity filters.
func (qb *QueryBuilder) BuildQuery(rootCondition *Condition, triggerID string) (string, []interface{}, error) {
	// Build the condition WHERE clause
	whereFragment, params, err := qb.BuildCondition(rootCondition, 1)
	if err != nil {
		return "", nil, fmt.Errorf("building condition: %w", err)
	}

	// Get table/alias info for entity type
	tableName, alias, _, hasDeletedAt := qb.entityTableInfo()

	// Build entity-specific WHERE clauses
	var entityFilters string
	if hasDeletedAt {
		entityFilters = fmt.Sprintf("%s.deleted_at IS NULL", alias)
	} else if qb.entityType == EntityTypeInteraction {
		// For interactions: only evaluate recent ones with sentiment data
		// The state tracker prevents double-firing within the lookback window
		entityFilters = fmt.Sprintf("%s.sentiment IS NOT NULL AND %s.occurred_at >= NOW() - INTERVAL '%d minutes'",
			alias, alias, InteractionLookbackMinutes)
	} else {
		entityFilters = "TRUE" // fallback, should not happen
	}

	query := fmt.Sprintf(`SELECT %s.* FROM %s %s
 WHERE %s
 AND %s`,
		alias, tableName, alias,
		entityFilters,
		whereFragment)

	return query, params, nil
}

// entityTableInfo returns table name, alias, ID column, and whether the table has a deleted_at column.
func (qb *QueryBuilder) entityTableInfo() (tableName, alias, idColumn string, hasDeletedAt bool) {
	switch qb.entityType {
	case EntityTypeCompany:
		return "companies", "c", "id", true
	case EntityTypeOpportunity:
		return "opportunities", "o", "id", true
	case EntityTypeInteraction:
		return "interactions", "i", "id", false // interactions table has no deleted_at column
	default:
		return "companies", "c", "id", true
	}
}
