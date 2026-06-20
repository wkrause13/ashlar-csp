package salesforce

import (
	"context"

	"github.com/solo-io/customer360/internal/db"
)

type FakeQuerier struct {
	db.Querier
	CountCustomFieldMappingsFn  func(context.Context, db.CountCustomFieldMappingsParams) (int64, error)
	GetFieldMappingFn           func(context.Context, db.GetFieldMappingParams) (db.FieldMapping, error)
	UpsertFieldMappingFn        func(context.Context, db.UpsertFieldMappingParams) (db.FieldMapping, error)
	GetEffectiveFieldMappingsFn func(context.Context, db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error)
}

func (f *FakeQuerier) CountCustomFieldMappings(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
	if f.CountCustomFieldMappingsFn != nil {
		return f.CountCustomFieldMappingsFn(ctx, arg)
	}
	return 0, nil
}

func (f *FakeQuerier) GetFieldMapping(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
	if f.GetFieldMappingFn != nil {
		return f.GetFieldMappingFn(ctx, arg)
	}
	return db.FieldMapping{}, nil
}

func (f *FakeQuerier) UpsertFieldMapping(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
	if f.UpsertFieldMappingFn != nil {
		return f.UpsertFieldMappingFn(ctx, arg)
	}
	return db.FieldMapping{}, nil
}

func (f *FakeQuerier) GetEffectiveFieldMappings(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
	if f.GetEffectiveFieldMappingsFn != nil {
		return f.GetEffectiveFieldMappingsFn(ctx, arg)
	}
	return nil, nil
}
