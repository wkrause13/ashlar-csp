package triggers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// StateTracker manages trigger entity state for transition detection.
// It tracks whether a trigger's conditions currently match for each entity,
// enabling fire-on-transition logic (only fire when conditions go from
// false to true, not repeatedly while true).
type StateTracker struct {
	queries db.Querier
	logger  *slog.Logger
}

// NewStateTracker creates a new StateTracker instance.
func NewStateTracker(queries db.Querier, logger *slog.Logger) *StateTracker {
	return &StateTracker{
		queries: queries,
		logger:  logger,
	}
}

// ShouldFire determines if a trigger should fire for an entity based on
// state transition logic. Returns true only if:
// - No previous state exists (first time seeing this entity)
// - Previous state has conditions_matched = false (transition from false to true)
//
// Returns false if the previous state has conditions_matched = true
// (already fired, waiting for reset).
func (s *StateTracker) ShouldFire(ctx context.Context, triggerID, entityID uuid.UUID) (bool, error) {
	state, err := s.queries.GetEntityState(ctx, db.GetEntityStateParams{
		TriggerID: uuidToPgtype(triggerID),
		EntityID:  uuidToPgtype(entityID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// No previous state - this is a first-time match, should fire
			s.logger.Debug("no previous state found, should fire",
				"triggerID", triggerID,
				"entityID", entityID,
			)
			return true, nil
		}
		return false, fmt.Errorf("getting entity state: %w", err)
	}

	// If previously matched, don't fire again (waiting for reset)
	// If previously not matched, this is a transition to true, should fire
	shouldFire := !state.ConditionsMatched

	s.logger.Debug("state transition check",
		"triggerID", triggerID,
		"entityID", entityID,
		"wasMatched", state.ConditionsMatched,
		"shouldFire", shouldFire,
	)

	return shouldFire, nil
}

// MarkMatched updates the entity state in the database.
// If matched is true, the entity is marked as having conditions matched.
// If matched is false, the entity is marked as not matching (reset state).
// The state_changed_at timestamp is only updated if the state actually changes.
func (s *StateTracker) MarkMatched(ctx context.Context, triggerID, entityID uuid.UUID, matched bool) error {
	err := s.queries.UpsertEntityState(ctx, db.UpsertEntityStateParams{
		TriggerID:         uuidToPgtype(triggerID),
		EntityID:          uuidToPgtype(entityID),
		ConditionsMatched: matched,
	})
	if err != nil {
		return fmt.Errorf("upserting entity state: %w", err)
	}

	s.logger.Debug("marked entity state",
		"triggerID", triggerID,
		"entityID", entityID,
		"matched", matched,
	)

	return nil
}

// ResetUnmatched marks all entities NOT in the provided matchedEntityIDs list
// as unmatched (conditions_matched = false). This is used after evaluation
// to reset entities that no longer match the trigger conditions.
func (s *StateTracker) ResetUnmatched(ctx context.Context, triggerID uuid.UUID, matchedEntityIDs []uuid.UUID) error {
	// Convert []uuid.UUID to []pgtype.UUID
	pgtypeIDs := make([]pgtype.UUID, len(matchedEntityIDs))
	for i, id := range matchedEntityIDs {
		pgtypeIDs[i] = uuidToPgtype(id)
	}

	err := s.queries.ResetUnmatchedEntities(ctx, db.ResetUnmatchedEntitiesParams{
		TriggerID: uuidToPgtype(triggerID),
		Column2:   pgtypeIDs,
	})
	if err != nil {
		return fmt.Errorf("resetting unmatched entities: %w", err)
	}

	s.logger.Debug("reset unmatched entities",
		"triggerID", triggerID,
		"matchedCount", len(matchedEntityIDs),
	)

	return nil
}

// GetMatchedEntityIDs returns all entity IDs currently marked as matched
// for the given trigger.
func (s *StateTracker) GetMatchedEntityIDs(ctx context.Context, triggerID uuid.UUID) ([]uuid.UUID, error) {
	pgtypeIDs, err := s.queries.ListMatchedEntityIDs(ctx, uuidToPgtype(triggerID))
	if err != nil {
		return nil, fmt.Errorf("listing matched entity IDs: %w", err)
	}

	// Convert []pgtype.UUID to []uuid.UUID
	result := make([]uuid.UUID, 0, len(pgtypeIDs))
	for _, pid := range pgtypeIDs {
		if pid.Valid {
			id, err := uuid.FromBytes(pid.Bytes[:])
			if err != nil {
				s.logger.Warn("invalid UUID in entity state",
					"triggerID", triggerID,
					"error", err,
				)
				continue
			}
			result = append(result, id)
		}
	}

	return result, nil
}

// ClearState removes all entity state for a trigger.
// This is typically called when a trigger is deleted.
func (s *StateTracker) ClearState(ctx context.Context, triggerID uuid.UUID) error {
	err := s.queries.DeleteEntityStateByTrigger(ctx, uuidToPgtype(triggerID))
	if err != nil {
		return fmt.Errorf("deleting entity state: %w", err)
	}

	s.logger.Debug("cleared entity state for trigger",
		"triggerID", triggerID,
	)

	return nil
}
