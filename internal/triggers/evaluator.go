package triggers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
)

// EvaluatorRegistry holds registered condition evaluators
type EvaluatorRegistry struct {
	evaluators map[ConditionType]ConditionEvaluator
	mu         sync.RWMutex
	logger     *slog.Logger
}

// NewEvaluatorRegistry creates a new evaluator registry
func NewEvaluatorRegistry(logger *slog.Logger) *EvaluatorRegistry {
	return &EvaluatorRegistry{
		evaluators: make(map[ConditionType]ConditionEvaluator),
		logger:     logger,
	}
}

// Register registers a condition evaluator
func (r *EvaluatorRegistry) Register(evaluator ConditionEvaluator) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evaluators[evaluator.Type()] = evaluator
}

// Get returns the evaluator for a condition type
func (r *EvaluatorRegistry) Get(condType ConditionType) (ConditionEvaluator, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	eval, ok := r.evaluators[condType]
	return eval, ok
}

// TreeEvaluator evaluates a condition tree
type TreeEvaluator struct {
	registry *EvaluatorRegistry
	logger   *slog.Logger
}

// NewTreeEvaluator creates a new tree evaluator
func NewTreeEvaluator(registry *EvaluatorRegistry, logger *slog.Logger) *TreeEvaluator {
	return &TreeEvaluator{
		registry: registry,
		logger:   logger,
	}
}

// EvaluateConditions evaluates a set of conditions for an entity
// Returns true if all conditions match (implicit AND at root level)
func (e *TreeEvaluator) EvaluateConditions(ctx context.Context, conditions []Condition, entity Entity) (bool, error) {
	if len(conditions) == 0 {
		return false, fmt.Errorf("no conditions to evaluate")
	}

	// Build condition tree
	tree := e.buildTree(conditions)
	if tree == nil {
		return false, fmt.Errorf("failed to build condition tree")
	}

	return e.evaluateNode(ctx, tree, entity)
}

// buildTree builds a condition tree from a flat list
func (e *TreeEvaluator) buildTree(conditions []Condition) *Condition {
	// Find root (no parent)
	var root *Condition
	childMap := make(map[string][]Condition) // parent ID -> children

	for i := range conditions {
		c := &conditions[i]
		if c.ParentConditionID == nil {
			root = c
		} else {
			parentID := c.ParentConditionID.String()
			childMap[parentID] = append(childMap[parentID], *c)
		}
	}

	if root == nil && len(conditions) > 0 {
		// If no explicit root, use first condition
		root = &conditions[0]
	}

	if root != nil {
		e.attachChildren(root, childMap)
	}

	return root
}

func (e *TreeEvaluator) attachChildren(node *Condition, childMap map[string][]Condition) {
	nodeID := node.ID.String()
	if children, ok := childMap[nodeID]; ok {
		node.Children = children
		for i := range node.Children {
			e.attachChildren(&node.Children[i], childMap)
		}
	}
}

// evaluateNode recursively evaluates a condition node
func (e *TreeEvaluator) evaluateNode(ctx context.Context, node *Condition, entity Entity) (bool, error) {
	switch node.Type {
	case ConditionTypeAnd:
		return e.evaluateAnd(ctx, node.Children, entity)
	case ConditionTypeOr:
		return e.evaluateOr(ctx, node.Children, entity)
	default:
		return e.evaluateLeaf(ctx, node, entity)
	}
}

// evaluateAnd evaluates AND logic - all children must match
func (e *TreeEvaluator) evaluateAnd(ctx context.Context, children []Condition, entity Entity) (bool, error) {
	if len(children) == 0 {
		return false, fmt.Errorf("AND condition has no children")
	}

	for i := range children {
		result, err := e.evaluateNode(ctx, &children[i], entity)
		if err != nil {
			return false, fmt.Errorf("evaluating child %d: %w", i, err)
		}
		if !result {
			// Short-circuit: one false means entire AND is false
			return false, nil
		}
	}
	return true, nil
}

// evaluateOr evaluates OR logic - at least one child must match
func (e *TreeEvaluator) evaluateOr(ctx context.Context, children []Condition, entity Entity) (bool, error) {
	if len(children) == 0 {
		return false, fmt.Errorf("OR condition has no children")
	}

	for i := range children {
		result, err := e.evaluateNode(ctx, &children[i], entity)
		if err != nil {
			return false, fmt.Errorf("evaluating child %d: %w", i, err)
		}
		if result {
			// Short-circuit: one true means entire OR is true
			return true, nil
		}
	}
	return false, nil
}

// evaluateLeaf evaluates a leaf condition using the appropriate evaluator
func (e *TreeEvaluator) evaluateLeaf(ctx context.Context, node *Condition, entity Entity) (bool, error) {
	evaluator, ok := e.registry.Get(node.Type)
	if !ok {
		return false, fmt.Errorf("no evaluator registered for condition type: %s", node.Type)
	}

	result, err := evaluator.Evaluate(ctx, entity, node.Config)
	if err != nil {
		e.logger.Warn("condition evaluation failed",
			"conditionType", node.Type,
			"conditionID", node.ID,
			"error", err,
		)
		return false, fmt.Errorf("evaluating %s: %w", node.Type, err)
	}

	e.logger.Debug("condition evaluated",
		"conditionType", node.Type,
		"conditionID", node.ID,
		"result", result,
	)

	return result, nil
}

// BaseConditionEvaluator provides common functionality for condition evaluators
type BaseConditionEvaluator struct {
	conditionType ConditionType
}

func (b *BaseConditionEvaluator) Type() ConditionType {
	return b.conditionType
}

// CompareWithOperator performs comparison based on operator
func CompareWithOperator(value float64, operator string, threshold float64) bool {
	switch operator {
	case "lte":
		return value <= threshold
	case "gte":
		return value >= threshold
	case "lt":
		return value < threshold
	case "gt":
		return value > threshold
	case "eq":
		return value == threshold
	default:
		return false
	}
}

// ParseConfig parses JSON config into a typed struct
func ParseConfig[T any](config json.RawMessage) (*T, error) {
	var result T
	if err := json.Unmarshal(config, &result); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	return &result, nil
}
