//go:build ignore
// +build ignore

// TODO: This file needs to be updated for the triggers redesign.
// It references db queries (ListExecutionsByEntity, DeleteOldExecutions)
// that need to be added to triggers.sql.

package triggers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/solo-io/customer360/internal/db"
)

// ExecutionStore handles trigger execution persistence
type ExecutionStore struct {
	queries db.Querier
	logger  *slog.Logger
}

// NewExecutionStore creates a new execution store
func NewExecutionStore(queries db.Querier, logger *slog.Logger) *ExecutionStore {
	return &ExecutionStore{
		queries: queries,
		logger:  logger,
	}
}

// RecordExecution saves an execution record to the database
func (s *ExecutionStore) RecordExecution(ctx context.Context, exec *Execution) error {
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

	_, err = s.queries.CreateTriggerExecution(ctx, db.CreateTriggerExecutionParams{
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
	if err != nil {
		return fmt.Errorf("creating execution record: %w", err)
	}

	s.logger.Debug("recorded execution",
		"executionID", exec.ID,
		"triggerID", exec.TriggerID,
		"entityID", exec.EntityID,
		"status", exec.Status,
	)

	return nil
}

// GetExecution retrieves an execution by ID
func (s *ExecutionStore) GetExecution(ctx context.Context, id uuid.UUID) (*Execution, error) {
	dbExec, err := s.queries.GetExecutionByID(ctx, uuidToPgtype(id))
	if err != nil {
		return nil, fmt.Errorf("getting execution: %w", err)
	}

	return s.dbToExecution(dbExec)
}

// ListByTrigger lists executions for a trigger
func (s *ExecutionStore) ListByTrigger(ctx context.Context, triggerID uuid.UUID, limit, offset int) ([]Execution, error) {
	dbExecs, err := s.queries.ListExecutionsByTriggerID(ctx, db.ListExecutionsByTriggerIDParams{
		TriggerID: uuidToPgtype(triggerID),
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("listing executions: %w", err)
	}

	executions := make([]Execution, len(dbExecs))
	for i, dbExec := range dbExecs {
		exec, err := s.dbToExecution(dbExec)
		if err != nil {
			return nil, fmt.Errorf("converting execution %d: %w", i, err)
		}
		executions[i] = *exec
	}

	return executions, nil
}

// ListByEntity lists executions for an entity
func (s *ExecutionStore) ListByEntity(ctx context.Context, entityType EntityType, entityID uuid.UUID, limit, offset int) ([]Execution, error) {
	dbExecs, err := s.queries.ListExecutionsByEntity(ctx, db.ListExecutionsByEntityParams{
		EntityType: string(entityType),
		EntityID:   uuidToPgtype(entityID),
		Limit:      int32(limit),
		Offset:     int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("listing executions: %w", err)
	}

	executions := make([]Execution, len(dbExecs))
	for i, dbExec := range dbExecs {
		exec, err := s.dbToExecution(dbExec)
		if err != nil {
			return nil, fmt.Errorf("converting execution %d: %w", i, err)
		}
		executions[i] = *exec
	}

	return executions, nil
}

// ListAll lists all executions
func (s *ExecutionStore) ListAll(ctx context.Context, limit, offset int) ([]Execution, error) {
	dbExecs, err := s.queries.ListAllExecutions(ctx, db.ListAllExecutionsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("listing executions: %w", err)
	}

	executions := make([]Execution, len(dbExecs))
	for i, dbExec := range dbExecs {
		exec, err := s.dbToExecution(dbExec)
		if err != nil {
			return nil, fmt.Errorf("converting execution %d: %w", i, err)
		}
		executions[i] = *exec
	}

	return executions, nil
}

// CountByTrigger counts executions for a trigger
func (s *ExecutionStore) CountByTrigger(ctx context.Context, triggerID uuid.UUID) (int64, error) {
	return s.queries.CountExecutionsByTriggerID(ctx, uuidToPgtype(triggerID))
}

// CountAll counts all executions
func (s *ExecutionStore) CountAll(ctx context.Context) (int64, error) {
	return s.queries.CountAllExecutions(ctx)
}

// CleanupOld deletes executions older than the specified number of days
func (s *ExecutionStore) CleanupOld(ctx context.Context, retentionDays int) error {
	if retentionDays <= 0 {
		return fmt.Errorf("retention days must be positive")
	}

	return s.queries.DeleteOldExecutions(ctx, fmt.Sprintf("%d", retentionDays))
}

func (s *ExecutionStore) dbToExecution(dbExec db.TriggerExecution) (*Execution, error) {
	exec := &Execution{
		ID:         pgtypeToUUID(dbExec.ID),
		TriggerID:  pgtypeToUUID(dbExec.TriggerID),
		EntityType: EntityType(dbExec.EntityType),
		EntityID:   pgtypeToUUID(dbExec.EntityID),
		Status:     ExecutionStatus(dbExec.Status),
		ChainDepth: int(dbExec.ChainDepth),
	}

	if dbExec.ExecutedAt.Valid {
		exec.ExecutedAt = dbExec.ExecutedAt.Time
	} else {
		exec.ExecutedAt = time.Now()
	}

	if dbExec.ErrorMessage.Valid {
		exec.ErrorMessage = dbExec.ErrorMessage.String
	}

	if dbExec.ParentExecutionID.Valid {
		id := pgtypeToUUID(dbExec.ParentExecutionID)
		exec.ParentExecutionID = &id
	}

	// Parse entity snapshot
	if len(dbExec.EntitySnapshot) > 0 {
		var snapshot map[string]interface{}
		if err := json.Unmarshal(dbExec.EntitySnapshot, &snapshot); err == nil {
			exec.EntitySnapshot = snapshot
		}
	}

	// Parse action results
	if len(dbExec.ActionResults) > 0 {
		var results []ActionResult
		if err := json.Unmarshal(dbExec.ActionResults, &results); err == nil {
			exec.ActionResults = results
		}
	}

	return exec, nil
}
