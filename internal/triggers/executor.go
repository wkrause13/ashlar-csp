package triggers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

// MaxChainDepth is the maximum allowed trigger chain depth for loop prevention
const MaxChainDepth = 5

// MaxRetryAttempts is the default maximum number of retry attempts for failed actions
const MaxRetryAttempts = 5

// MaxRetryDelay is the maximum delay between retry attempts (capped at 1 hour)
const MaxRetryDelay = time.Hour

// ExecutorRegistry holds registered action executors
type ExecutorRegistry struct {
	executors map[ActionType]ActionExecutor
	mu        sync.RWMutex
	logger    *slog.Logger
}

// NewExecutorRegistry creates a new executor registry
func NewExecutorRegistry(logger *slog.Logger) *ExecutorRegistry {
	return &ExecutorRegistry{
		executors: make(map[ActionType]ActionExecutor),
		logger:    logger,
	}
}

// Register registers an action executor
func (r *ExecutorRegistry) Register(executor ActionExecutor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.executors[executor.Type()] = executor
}

// Get returns the executor for an action type
func (r *ExecutorRegistry) Get(actionType ActionType) (ActionExecutor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	exec, ok := r.executors[actionType]
	return exec, ok
}

// TriggerExecutor orchestrates trigger execution
type TriggerExecutor struct {
	registry *ExecutorRegistry
	queries  db.Querier
	pool     *pgxpool.Pool
	logger   *slog.Logger
}

// NewTriggerExecutor creates a new trigger executor
func NewTriggerExecutor(
	registry *ExecutorRegistry,
	queries db.Querier,
	pool *pgxpool.Pool,
	logger *slog.Logger,
) *TriggerExecutor {
	return &TriggerExecutor{
		registry: registry,
		queries:  queries,
		pool:     pool,
		logger:   logger,
	}
}

// Execute runs all actions for a trigger and records the execution
func (e *TriggerExecutor) Execute(
	ctx context.Context,
	trigger *Trigger,
	entity Entity,
	chainDepth int,
	parentExecID *uuid.UUID,
) (*Execution, error) {
	// Check chain depth for loop prevention
	if chainDepth >= MaxChainDepth {
		e.logger.Warn("trigger chain depth exceeded",
			"triggerID", trigger.ID,
			"chainDepth", chainDepth,
		)
		return nil, fmt.Errorf("trigger chain depth exceeded (max: %d)", MaxChainDepth)
	}

	startTime := time.Now()
	execution := &Execution{
		ID:                uuid.New(),
		TriggerID:         trigger.ID,
		EntityType:        entity.Type,
		EntityID:          entity.ID,
		EntitySnapshot:    entity.Data,
		ExecutedAt:        startTime,
		ChainDepth:        chainDepth,
		ParentExecutionID: parentExecID,
		ActionResults:     make([]ActionResult, 0, len(trigger.Actions)),
	}

	// Track failed actions for retry queue
	type failedAction struct {
		action Action
		err    error
	}
	var failedActions []failedAction

	// Execute each action in order
	var hasFailure bool
	for _, action := range trigger.Actions {
		result, err := e.executeAction(ctx, trigger, entity, action)
		if err != nil {
			e.logger.Error("action execution failed",
				"triggerID", trigger.ID,
				"actionID", action.ID,
				"actionType", action.Type,
				"error", err,
			)
			result = &ActionResult{
				ActionID:     action.ID,
				ActionType:   action.Type,
				Status:       ExecutionStatusFailed,
				ErrorMessage: err.Error(),
			}
			hasFailure = true
			// Track failed action for retry queue
			failedActions = append(failedActions, failedAction{action: action, err: err})
		}
		execution.ActionResults = append(execution.ActionResults, *result)
	}

	// Determine overall execution status
	if hasFailure {
		allFailed := true
		for _, r := range execution.ActionResults {
			if r.Status == ExecutionStatusSuccess {
				allFailed = false
				break
			}
		}
		if allFailed {
			execution.Status = ExecutionStatusFailed
			execution.ErrorMessage = "all actions failed"
		} else {
			execution.Status = ExecutionStatusPartial
			execution.ErrorMessage = "some actions failed"
		}
	} else {
		execution.Status = ExecutionStatusSuccess
	}

	// Record execution to database
	var recordingSucceeded bool
	if err := e.recordExecution(ctx, execution); err != nil {
		e.logger.Error("failed to record execution", "error", err)
		// Don't fail the execution just because recording failed
	} else {
		recordingSucceeded = true
	}

	// Queue failed actions for retry
	for _, fa := range failedActions {
		// Only reference execution ID if it was successfully recorded
		var execID *uuid.UUID
		if recordingSucceeded {
			execID = &execution.ID
		}
		if err := e.queueRetry(ctx, trigger, &fa.action, entity, execID, 0, fa.err.Error()); err != nil {
			e.logger.Error("failed to queue action for retry",
				"triggerID", trigger.ID,
				"actionID", fa.action.ID,
				"error", err,
			)
			// Don't fail the execution just because retry queuing failed
		}
	}

	// Update trigger last_fired_at
	if err := e.queries.UpdateTriggerLastFired(ctx, uuidToPgtype(trigger.ID)); err != nil {
		e.logger.Error("failed to update trigger last_fired_at", "error", err)
	}

	e.logger.Info("trigger executed",
		"triggerID", trigger.ID,
		"entityID", entity.ID,
		"status", execution.Status,
		"duration", time.Since(startTime),
	)

	return execution, nil
}

func (e *TriggerExecutor) executeAction(
	ctx context.Context,
	trigger *Trigger,
	entity Entity,
	action Action,
) (*ActionResult, error) {
	executor, ok := e.registry.Get(action.Type)
	if !ok {
		return nil, fmt.Errorf("no executor registered for action type: %s", action.Type)
	}

	return executor.Execute(ctx, trigger, entity, action)
}

func (e *TriggerExecutor) recordExecution(ctx context.Context, exec *Execution) error {
	// Convert action results to JSON
	resultsJSON, err := json.Marshal(exec.ActionResults)
	if err != nil {
		return fmt.Errorf("marshaling action results: %w", err)
	}

	// Convert entity snapshot to JSON
	var snapshotJSON []byte
	if exec.EntitySnapshot != nil {
		snapshotJSON, err = json.Marshal(exec.EntitySnapshot)
		if err != nil {
			return fmt.Errorf("marshaling entity snapshot: %w", err)
		}
	}

	_, err = e.queries.CreateTriggerExecution(ctx, db.CreateTriggerExecutionParams{
		TriggerID:         uuidToPgtype(exec.TriggerID),
		EntityType:        string(exec.EntityType),
		EntityID:          uuidToPgtype(exec.EntityID),
		EntitySnapshot:    snapshotJSON,
		Status:            string(exec.Status),
		ActionResults:     resultsJSON,
		ErrorMessage:      textToPgtype(exec.ErrorMessage),
		ChainDepth:        int32(exec.ChainDepth),
		ParentExecutionID: uuidPtrToPgtype(exec.ParentExecutionID),
	})
	return err
}

// BaseActionExecutor provides common functionality for action executors
type BaseActionExecutor struct {
	actionType ActionType
	logger     *slog.Logger
}

func (b *BaseActionExecutor) Type() ActionType {
	return b.actionType
}

// calculateNextRetry calculates the next retry time using exponential backoff
// Retry schedule: 1m, 2m, 4m, 8m, 16m (capped at 1 hour)
func calculateNextRetry(attempt int) time.Time {
	// Exponential backoff: 2^attempt minutes (starting from attempt 0)
	// Attempt 0: 1m, Attempt 1: 2m, Attempt 2: 4m, Attempt 3: 8m, Attempt 4: 16m
	delay := time.Duration(1<<attempt) * time.Minute
	if delay > MaxRetryDelay {
		delay = MaxRetryDelay
	}
	return time.Now().Add(delay)
}

// queueRetry creates an action_retries record for a failed action
func (e *TriggerExecutor) queueRetry(
	ctx context.Context,
	trigger *Trigger,
	action *Action,
	entity Entity,
	executionID *uuid.UUID, // nil if execution recording failed
	attemptCount int,
	lastError string,
) error {
	// Serialize entity snapshot for retry context
	snapshotJSON, err := json.Marshal(entity.Data)
	if err != nil {
		return fmt.Errorf("marshaling entity snapshot for retry: %w", err)
	}

	nextRetry := calculateNextRetry(attemptCount)

	_, err = e.queries.CreateActionRetry(ctx, db.CreateActionRetryParams{
		TriggerID:           uuidToPgtype(trigger.ID),
		ActionID:            uuidToPgtype(action.ID),
		EntityType:          string(entity.Type),
		EntityID:            uuidToPgtype(entity.ID),
		EntitySnapshot:      snapshotJSON,
		AttemptCount:        int32(attemptCount),
		MaxAttempts:         int32(MaxRetryAttempts),
		NextRetryAt:         timeToPgtype(nextRetry),
		LastError:           textToPgtype(lastError),
		OriginalExecutionID: uuidPtrToPgtype(executionID),
	})
	if err != nil {
		return fmt.Errorf("creating action retry record: %w", err)
	}

	e.logger.Info("queued action for retry",
		"triggerID", trigger.ID,
		"actionID", action.ID,
		"entityID", entity.ID,
		"attemptCount", attemptCount,
		"nextRetryAt", nextRetry,
	)

	return nil
}
