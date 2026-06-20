package triggers

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SummaryGenerator generates human-readable summaries for triggers
type SummaryGenerator struct{}

// NewSummaryGenerator creates a new summary generator
func NewSummaryGenerator() *SummaryGenerator {
	return &SummaryGenerator{}
}

// GenerateConditionSummary generates a human-readable summary of a condition tree
func (g *SummaryGenerator) GenerateConditionSummary(conditions []Condition) string {
	if len(conditions) == 0 {
		return "No conditions"
	}

	// Find root condition (no parent)
	var root *Condition
	for i := range conditions {
		if conditions[i].ParentConditionID == nil {
			root = &conditions[i]
			break
		}
	}

	if root == nil {
		// If no clear root, just summarize all conditions with AND
		parts := make([]string, 0, len(conditions))
		for _, c := range conditions {
			if summary := g.summarizeCondition(c); summary != "" {
				parts = append(parts, summary)
			}
		}
		return strings.Join(parts, " AND ")
	}

	return g.summarizeConditionTree(*root, conditions)
}

// GenerateActionSummary generates a human-readable summary of actions
func (g *SummaryGenerator) GenerateActionSummary(actions []Action) string {
	if len(actions) == 0 {
		return "No actions"
	}

	parts := make([]string, 0, len(actions))
	for _, a := range actions {
		if summary := g.summarizeAction(a); summary != "" {
			parts = append(parts, summary)
		}
	}

	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts, ", then ")
}

func (g *SummaryGenerator) summarizeConditionTree(root Condition, allConditions []Condition) string {
	// Build children for this node
	children := g.findChildren(root.ID, allConditions)

	if root.Type == ConditionTypeAnd || root.Type == ConditionTypeOr {
		if len(children) == 0 {
			return ""
		}

		operator := " AND "
		if root.Type == ConditionTypeOr {
			operator = " OR "
		}

		parts := make([]string, 0, len(children))
		for _, child := range children {
			if summary := g.summarizeConditionTree(child, allConditions); summary != "" {
				parts = append(parts, summary)
			}
		}

		if len(parts) == 0 {
			return ""
		}
		if len(parts) == 1 {
			return parts[0]
		}
		return "(" + strings.Join(parts, operator) + ")"
	}

	return g.summarizeCondition(root)
}

func (g *SummaryGenerator) findChildren(parentID interface{}, allConditions []Condition) []Condition {
	var children []Condition
	for _, c := range allConditions {
		if c.ParentConditionID != nil && *c.ParentConditionID == parentID {
			children = append(children, c)
		}
	}
	return children
}

func (g *SummaryGenerator) summarizeCondition(c Condition) string {
	switch c.Type {
	case ConditionTypeTimeBeforeDate:
		var cfg TimeBeforeDateConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("%d days before %s", cfg.Days, cfg.Field)
		}

	case ConditionTypeTimeAfterDate:
		var cfg TimeAfterDateConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("%d days after %s", cfg.Days, cfg.Field)
		}

	case ConditionTypeTimeInStage:
		var cfg TimeInStageConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("in %s stage for %d+ days", cfg.StageValue, cfg.DaysThreshold)
		}

	case ConditionTypeSentimentThreshold:
		var cfg ThresholdConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("sentiment %s %.2f", g.operatorToSymbol(cfg.Operator), cfg.Value)
		}

	case ConditionTypeSeverityThreshold:
		var cfg ThresholdConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("severity %s %.0f%%", g.operatorToSymbol(cfg.Operator), cfg.Value*100)
		}

	case ConditionTypeAffectThreshold:
		var cfg ThresholdConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("affect %s %.0f%%", g.operatorToSymbol(cfg.Operator), cfg.Value*100)
		}

	case ConditionTypeFieldEquals:
		var cfg FieldEqualsConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("%s = %v", cfg.Field, cfg.Value)
		}

	case ConditionTypeFieldNotEquals:
		var cfg FieldNotEqualsConfig
		if err := json.Unmarshal(c.Config, &cfg); err == nil {
			return fmt.Sprintf("%s != %v", cfg.Field, cfg.Value)
		}
	}

	return string(c.Type)
}

func (g *SummaryGenerator) summarizeAction(a Action) string {
	switch a.Type {
	case ActionTypeSlackMessage:
		var cfg SlackMessageConfig
		if err := json.Unmarshal(a.Config, &cfg); err == nil {
			if cfg.Channel != "" {
				return fmt.Sprintf("send Slack to %s", cfg.Channel)
			}
			if cfg.WebhookName != "" {
				return fmt.Sprintf("send Slack via %s", cfg.WebhookName)
			}
			return "send Slack notification"
		}
		return "send Slack notification"

	case ActionTypeFieldMutation:
		var cfg FieldMutationConfig
		if err := json.Unmarshal(a.Config, &cfg); err == nil {
			return fmt.Sprintf("set %s to %v", cfg.Field, cfg.Value)
		}
		return "update field"

	case ActionTypeAgentInvocation:
		var cfg AgentInvocationConfig
		if err := json.Unmarshal(a.Config, &cfg); err == nil {
			return fmt.Sprintf("invoke %s agent", cfg.AgentName)
		}
		return "invoke agent"
	}

	return string(a.Type)
}

func (g *SummaryGenerator) operatorToSymbol(op string) string {
	switch op {
	case "lte":
		return "<="
	case "gte":
		return ">="
	case "lt":
		return "<"
	case "gt":
		return ">"
	case "eq":
		return "="
	default:
		return op
	}
}
