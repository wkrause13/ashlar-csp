package salesforce

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/db"
)

func TestMappingService_GetEffectiveMappings(t *testing.T) {
	ctx := context.Background()
	customerID := "customer-1"
	objectName := "Account"

	t.Run("delegates to querier correctly", func(t *testing.T) {
		expectedMappings := []db.FieldMapping{
			{SfFieldName: "Name", LocalFieldName: "name", Direction: "receive"},
			{SfFieldName: "Custom__c", LocalFieldName: "custom", Direction: "bidirectional"},
		}

		fake := &FakeQuerier{
			GetEffectiveFieldMappingsFn: func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
				assert.Equal(t, customerID, arg.CustomerID)
				assert.Equal(t, objectName, arg.ObjectName)
				return expectedMappings, nil
			},
		}
		service := NewMappingService(fake)

		result, err := service.GetEffectiveMappings(ctx, objectName, customerID)
		assert.NoError(t, err)
		assert.Equal(t, expectedMappings, result)
	})
}
