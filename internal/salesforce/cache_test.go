package salesforce

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/db"
)

func TestMappingCache_LoadForObject(t *testing.T) {
	ctx := context.Background()
	customerID := "customer-1"
	objectName := "Account"

	t.Run("loads and caches mappings", func(t *testing.T) {
		callCount := 0
		expectedMappings := []db.FieldMapping{
			{SfFieldName: "Name", LocalFieldName: "name", Direction: "receive"},
		}

		fake := &FakeQuerier{
			GetEffectiveFieldMappingsFn: func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
				callCount++
				assert.Equal(t, customerID, arg.CustomerID)
				assert.Equal(t, objectName, arg.ObjectName)
				return expectedMappings, nil
			},
		}

		// Create a mock MappingService that uses our fake querier
		// In reality MappingCache might depend on MappingService or Querier directly
		// Here we'll make it depend on Querier for simplicity as per design
		cache := NewMappingCache(fake)

		// First load - should hit DB
		mappings, err := cache.LoadForObject(ctx, objectName, customerID)
		assert.NoError(t, err)
		assert.Equal(t, expectedMappings, mappings)
		assert.Equal(t, 1, callCount)

		// Second load - should use cache
		mappings, err = cache.LoadForObject(ctx, objectName, customerID)
		assert.NoError(t, err)
		assert.Equal(t, expectedMappings, mappings)
		assert.Equal(t, 1, callCount)
	})

	t.Run("handles cache misses correctly", func(t *testing.T) {
		fake := &FakeQuerier{
			GetEffectiveFieldMappingsFn: func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
				return []db.FieldMapping{}, nil
			},
		}
		cache := NewMappingCache(fake)

		// Load for a different object
		mappings, err := cache.LoadForObject(ctx, "Contact", customerID)
		assert.NoError(t, err)
		assert.Empty(t, mappings)
	})
}
