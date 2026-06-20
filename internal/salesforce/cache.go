package salesforce

import (
	"context"
	"fmt"
	"sync"

	"github.com/solo-io/customer360/internal/db"
)

type MappingCache struct {
	q     db.Querier
	mu    sync.RWMutex
	cache map[string][]db.FieldMapping
}

func NewMappingCache(q db.Querier) *MappingCache {
	return &MappingCache{
		q:     q,
		cache: make(map[string][]db.FieldMapping),
	}
}

func (c *MappingCache) LoadForObject(ctx context.Context, objectName, customerID string) ([]db.FieldMapping, error) {
	key := fmt.Sprintf("%s:%s", objectName, customerID)

	c.mu.RLock()
	if mappings, ok := c.cache[key]; ok {
		c.mu.RUnlock()
		return mappings, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double check
	if mappings, ok := c.cache[key]; ok {
		return mappings, nil
	}

	mappings, err := c.q.GetEffectiveFieldMappings(ctx, db.GetEffectiveFieldMappingsParams{
		ObjectName: objectName,
		CustomerID: customerID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load effective mappings: %w", err)
	}

	c.cache[key] = mappings
	return mappings, nil
}

func (c *MappingCache) Invalidate(objectName, customerID string) {
	key := fmt.Sprintf("%s:%s", objectName, customerID)
	c.mu.Lock()
	delete(c.cache, key)
	c.mu.Unlock()
}
