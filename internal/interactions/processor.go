package interactions

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// ProcessOptions configures batch processing for a source
type ProcessOptions struct {
	Since     *time.Time
	CompanyID *pgtype.UUID
	Limit     int
	Offset    int
}

// SourceProcessor extracts interactions from a source table
type SourceProcessor interface {
	// SourceType returns the source type this processor handles
	SourceType() SourceType

	// Count returns the total number of records to process
	Count(ctx context.Context, opts ProcessOptions) (int, error)

	// ProcessBatch processes a batch of source records into interactions and chunks
	// Returns the result for this batch
	ProcessBatch(ctx context.Context, opts ProcessOptions) (*SourceResult, error)
}

// ProcessorRegistry manages source processors
type ProcessorRegistry struct {
	processors map[SourceType]SourceProcessor
}

// NewProcessorRegistry creates a new registry
func NewProcessorRegistry() *ProcessorRegistry {
	return &ProcessorRegistry{
		processors: make(map[SourceType]SourceProcessor),
	}
}

// Register adds a processor to the registry
func (r *ProcessorRegistry) Register(processor SourceProcessor) {
	r.processors[processor.SourceType()] = processor
}

// Get retrieves a processor by source type
func (r *ProcessorRegistry) Get(sourceType SourceType) (SourceProcessor, bool) {
	p, ok := r.processors[sourceType]
	return p, ok
}

// GetAll returns all registered processors
func (r *ProcessorRegistry) GetAll() []SourceProcessor {
	processors := make([]SourceProcessor, 0, len(r.processors))
	for _, p := range r.processors {
		processors = append(processors, p)
	}
	return processors
}

// GetByTypes returns processors for the specified source types
func (r *ProcessorRegistry) GetByTypes(types []SourceType) []SourceProcessor {
	if len(types) == 0 {
		return r.GetAll()
	}

	processors := make([]SourceProcessor, 0, len(types))
	for _, t := range types {
		if p, ok := r.processors[t]; ok {
			processors = append(processors, p)
		}
	}
	return processors
}
