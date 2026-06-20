package triggers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/solo-io/customer360/internal/db"
)

// DefaultWorkerPoolSize is the default number of concurrent trigger evaluations
const DefaultWorkerPoolSize = 10

// DefaultTickInterval is the default scheduler tick interval
const DefaultTickInterval = time.Minute

// Scheduler runs scheduled trigger evaluations and processes retries
type Scheduler struct {
	engine     *TriggerEngine
	queries    db.Querier
	logger     *slog.Logger
	interval   time.Duration
	workerPool chan struct{}
	stopCh     chan struct{}
	mu         sync.Mutex
	running    bool
}

// SchedulerOption is a functional option for configuring the Scheduler
type SchedulerOption func(*Scheduler)

// WithInterval sets the scheduler tick interval
func WithInterval(interval time.Duration) SchedulerOption {
	return func(s *Scheduler) {
		s.interval = interval
	}
}

// WithWorkerPoolSize sets the worker pool size for concurrent evaluation
func WithWorkerPoolSize(size int) SchedulerOption {
	return func(s *Scheduler) {
		s.workerPool = make(chan struct{}, size)
	}
}

// NewScheduler creates a new trigger scheduler
func NewScheduler(
	engine *TriggerEngine,
	queries db.Querier,
	logger *slog.Logger,
	opts ...SchedulerOption,
) *Scheduler {
	s := &Scheduler{
		engine:     engine,
		queries:    queries,
		logger:     logger,
		interval:   DefaultTickInterval,
		workerPool: make(chan struct{}, DefaultWorkerPoolSize),
		stopCh:     make(chan struct{}),
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

// Start begins the scheduler loop
//
// Every tick (1 minute default):
// 1. Process pending retries
// 2. Find triggers due for evaluation
// 3. Evaluate triggers concurrently (bounded worker pool)
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("scheduler already running")
	}
	s.running = true
	s.mu.Unlock()

	s.logger.Info("starting trigger scheduler",
		"interval", s.interval,
		"workerPoolSize", cap(s.workerPool),
	)

	// Run immediately on start
	s.tick(ctx)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler context canceled, stopping")
			return ctx.Err()
		case <-s.stopCh:
			s.logger.Info("scheduler received stop signal")
			return nil
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// Stop stops the scheduler
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		close(s.stopCh)
		s.running = false
	}
}

// tick performs one scheduler iteration: process retries, then evaluate triggers
func (s *Scheduler) tick(ctx context.Context) {
	s.logger.Debug("scheduler tick starting")

	// Step 1: Process pending retries
	if err := s.processRetries(ctx); err != nil {
		s.logger.Error("failed to process retries", "error", err)
	}

	// Step 2: Find triggers ready for evaluation
	triggers, err := s.engine.ListTriggersReadyForEvaluation(ctx)
	if err != nil {
		s.logger.Error("failed to list triggers ready for evaluation", "error", err)
		return
	}

	if len(triggers) == 0 {
		s.logger.Debug("no triggers ready for evaluation")
		return
	}

	s.logger.Info("evaluating triggers", "count", len(triggers))

	// Step 3: Evaluate triggers concurrently
	s.evaluateTriggersConcurrently(ctx, triggers)
}

// evaluateTriggersConcurrently evaluates multiple triggers using a bounded worker pool
func (s *Scheduler) evaluateTriggersConcurrently(ctx context.Context, triggers []*Trigger) {
	var wg sync.WaitGroup

TriggerLoop:
	for _, trigger := range triggers {
		// Check context before starting new work
		select {
		case <-ctx.Done():
			s.logger.Warn("context canceled, stopping trigger evaluation")
			break TriggerLoop
		default:
		}

		// Acquire worker slot
		s.workerPool <- struct{}{}
		wg.Add(1)

		go func(t *Trigger) {
			defer wg.Done()
			defer func() { <-s.workerPool }() // Release worker slot

			if err := s.engine.EvaluateTrigger(ctx, t); err != nil {
				s.logger.Error("trigger evaluation failed",
					"triggerID", t.ID,
					"name", t.Name,
					"error", err,
				)
			}
		}(trigger)
	}

	wg.Wait()
}

// processRetries processes all pending action retries that are due
func (s *Scheduler) processRetries(ctx context.Context) error {
	retries, err := s.queries.ListPendingRetries(ctx, timeToPgtype(time.Now()))
	if err != nil {
		return fmt.Errorf("listing pending retries: %w", err)
	}

	if len(retries) == 0 {
		return nil
	}

	s.logger.Info("processing pending retries", "count", len(retries))

	var processedCount, successCount, failedCount int

	for _, retry := range retries {
		processedCount++

		if err := s.processRetry(ctx, retry); err != nil {
			failedCount++
			s.logger.Error("failed to process retry",
				"retryID", pgtypeToUUID(retry.ID),
				"triggerID", pgtypeToUUID(retry.TriggerID),
				"actionID", pgtypeToUUID(retry.ActionID),
				"error", err,
			)
		} else {
			successCount++
		}
	}

	s.logger.Info("retry processing completed",
		"processed", processedCount,
		"success", successCount,
		"failed", failedCount,
	)

	return nil
}

// processRetry processes a single action retry
func (s *Scheduler) processRetry(ctx context.Context, retry db.ActionRetry) error {
	retryID := pgtypeToUUID(retry.ID)
	triggerID := pgtypeToUUID(retry.TriggerID)
	actionID := pgtypeToUUID(retry.ActionID)
	entityID := pgtypeToUUID(retry.EntityID)
	attemptCount := int(retry.AttemptCount) + 1

	s.logger.Debug("processing retry",
		"retryID", retryID,
		"triggerID", triggerID,
		"actionID", actionID,
		"attempt", attemptCount,
		"maxAttempts", retry.MaxAttempts,
	)

	// Load the trigger
	trigger, err := s.engine.LoadTrigger(ctx, triggerID)
	if err != nil {
		// Trigger may have been deleted; remove the retry
		s.logger.Warn("trigger not found for retry, deleting retry",
			"retryID", retryID,
			"triggerID", triggerID,
		)
		return s.queries.DeleteRetry(ctx, retry.ID)
	}

	// Find the action in the trigger
	var action *Action
	for i := range trigger.Actions {
		if trigger.Actions[i].ID == actionID {
			action = &trigger.Actions[i]
			break
		}
	}

	if action == nil {
		// Action may have been deleted; remove the retry
		s.logger.Warn("action not found for retry, deleting retry",
			"retryID", retryID,
			"actionID", actionID,
		)
		return s.queries.DeleteRetry(ctx, retry.ID)
	}

	// Reconstruct the entity from the snapshot
	entity, err := s.entityFromSnapshot(retry)
	if err != nil {
		return fmt.Errorf("reconstructing entity from snapshot: %w", err)
	}

	// Execute the action
	executor, ok := s.engine.executor.registry.Get(action.Type)
	if !ok {
		// No executor for this action type; mark as permanently failed
		s.logger.Error("no executor for action type, marking retry failed",
			"retryID", retryID,
			"actionType", action.Type,
		)
		return s.queries.MarkRetryFailed(ctx, retry.ID)
	}

	result, execErr := executor.Execute(ctx, trigger, entity, *action)

	if execErr != nil {
		s.logger.Warn("retry action execution failed",
			"retryID", retryID,
			"actionID", actionID,
			"attempt", attemptCount,
			"error", execErr,
		)

		// Check if we've exhausted retries
		if int32(attemptCount) >= retry.MaxAttempts {
			s.logger.Warn("retry max attempts reached, marking failed",
				"retryID", retryID,
				"attemptCount", attemptCount,
				"maxAttempts", retry.MaxAttempts,
			)
			return s.queries.MarkRetryFailed(ctx, retry.ID)
		}

		// Schedule next retry with exponential backoff
		nextRetryAt := calculateNextRetry(attemptCount)
		return s.queries.UpdateRetryForNextAttempt(ctx, db.UpdateRetryForNextAttemptParams{
			ID:           retry.ID,
			AttemptCount: int32(attemptCount),
			NextRetryAt:  timeToPgtype(nextRetryAt),
			LastError:    textToPgtype(execErr.Error()),
		})
	}

	// Success! Delete the retry record
	s.logger.Info("retry action succeeded",
		"retryID", retryID,
		"actionID", actionID,
		"entityID", entityID,
		"attempt", attemptCount,
		"status", result.Status,
	)

	return s.queries.DeleteRetry(ctx, retry.ID)
}

// entityFromSnapshot reconstructs an Entity from a retry record's snapshot
func (s *Scheduler) entityFromSnapshot(retry db.ActionRetry) (Entity, error) {
	var data map[string]interface{}
	if len(retry.EntitySnapshot) > 0 {
		if err := json.Unmarshal(retry.EntitySnapshot, &data); err != nil {
			return Entity{}, fmt.Errorf("unmarshaling entity snapshot: %w", err)
		}
	}

	return Entity{
		ID:   pgtypeToUUID(retry.EntityID),
		Type: EntityType(retry.EntityType),
		Data: data,
	}, nil
}

// SetInterval sets the evaluation interval (for testing)
func (s *Scheduler) SetInterval(interval time.Duration) {
	s.interval = interval
}
