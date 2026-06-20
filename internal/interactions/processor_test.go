package interactions

import (
	"context"
	"testing"
)

// mockProcessor is a test implementation of SourceProcessor
type mockProcessor struct {
	sourceType SourceType
	count      int
}

func (m *mockProcessor) SourceType() SourceType {
	return m.sourceType
}

func (m *mockProcessor) Count(ctx context.Context, opts ProcessOptions) (int, error) {
	return m.count, nil
}

func (m *mockProcessor) ProcessBatch(ctx context.Context, opts ProcessOptions) (*SourceResult, error) {
	return &SourceResult{
		SourceType:          m.sourceType,
		RecordsProcessed:    m.count,
		InteractionsCreated: m.count,
	}, nil
}

func TestNewProcessorRegistry(t *testing.T) {
	registry := NewProcessorRegistry()

	if registry == nil {
		t.Fatal("NewProcessorRegistry returned nil")
		return
	}
	if registry.processors == nil {
		t.Error("processors map is nil")
	}
	if len(registry.processors) != 0 {
		t.Errorf("expected 0 processors, got %d", len(registry.processors))
	}
}

func TestProcessorRegistry_Register(t *testing.T) {
	registry := NewProcessorRegistry()
	processor := &mockProcessor{sourceType: SourceTypeGmailEmail}

	registry.Register(processor)

	// Check processor was registered
	p, ok := registry.Get(SourceTypeGmailEmail)
	if !ok {
		t.Error("processor not found after Register")
	}
	if p != processor {
		t.Error("registered processor is not the same as retrieved")
	}
}

func TestProcessorRegistry_Get(t *testing.T) {
	registry := NewProcessorRegistry()
	processor := &mockProcessor{sourceType: SourceTypeGongCall}
	registry.Register(processor)

	tests := []struct {
		name       string
		sourceType SourceType
		wantOK     bool
	}{
		{
			name:       "existing processor",
			sourceType: SourceTypeGongCall,
			wantOK:     true,
		},
		{
			name:       "non-existent processor",
			sourceType: SourceTypeGmailEmail,
			wantOK:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok := registry.Get(tt.sourceType)
			if ok != tt.wantOK {
				t.Errorf("Get() ok = %v, want %v", ok, tt.wantOK)
			}
			if tt.wantOK && p == nil {
				t.Error("expected non-nil processor")
			}
		})
	}
}

func TestProcessorRegistry_GetAll(t *testing.T) {
	registry := NewProcessorRegistry()

	// Initially empty
	processors := registry.GetAll()
	if len(processors) != 0 {
		t.Errorf("expected 0 processors, got %d", len(processors))
	}

	// Add some processors
	p1 := &mockProcessor{sourceType: SourceTypeGmailEmail}
	p2 := &mockProcessor{sourceType: SourceTypeGongCall}
	p3 := &mockProcessor{sourceType: SourceTypeZendeskComment}

	registry.Register(p1)
	registry.Register(p2)
	registry.Register(p3)

	processors = registry.GetAll()
	if len(processors) != 3 {
		t.Errorf("expected 3 processors, got %d", len(processors))
	}
}

func TestProcessorRegistry_GetByTypes(t *testing.T) {
	registry := NewProcessorRegistry()

	p1 := &mockProcessor{sourceType: SourceTypeGmailEmail}
	p2 := &mockProcessor{sourceType: SourceTypeGongCall}
	p3 := &mockProcessor{sourceType: SourceTypeZendeskComment}

	registry.Register(p1)
	registry.Register(p2)
	registry.Register(p3)

	tests := []struct {
		name      string
		types     []SourceType
		wantCount int
	}{
		{
			name:      "empty slice returns all",
			types:     []SourceType{},
			wantCount: 3,
		},
		{
			name:      "single type",
			types:     []SourceType{SourceTypeGmailEmail},
			wantCount: 1,
		},
		{
			name:      "multiple types",
			types:     []SourceType{SourceTypeGmailEmail, SourceTypeGongCall},
			wantCount: 2,
		},
		{
			name:      "non-existent type",
			types:     []SourceType{SourceTypeActivityLog},
			wantCount: 0,
		},
		{
			name:      "mixed existing and non-existent",
			types:     []SourceType{SourceTypeGmailEmail, SourceTypeActivityLog},
			wantCount: 1,
		},
		{
			name:      "all types",
			types:     []SourceType{SourceTypeGmailEmail, SourceTypeGongCall, SourceTypeZendeskComment},
			wantCount: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			processors := registry.GetByTypes(tt.types)
			if len(processors) != tt.wantCount {
				t.Errorf("GetByTypes() returned %d processors, want %d", len(processors), tt.wantCount)
			}
		})
	}
}

func TestProcessorRegistry_Register_Overwrite(t *testing.T) {
	registry := NewProcessorRegistry()

	p1 := &mockProcessor{sourceType: SourceTypeGmailEmail, count: 10}
	p2 := &mockProcessor{sourceType: SourceTypeGmailEmail, count: 20}

	registry.Register(p1)
	registry.Register(p2)

	// Last registered should win
	processors := registry.GetAll()
	if len(processors) != 1 {
		t.Errorf("expected 1 processor, got %d", len(processors))
	}

	p, ok := registry.Get(SourceTypeGmailEmail)
	if !ok {
		t.Fatal("processor not found")
	}
	if p != p2 {
		t.Error("expected p2 to be the registered processor")
	}

	// Count should be from p2
	count, _ := p.Count(context.Background(), ProcessOptions{})
	if count != 20 {
		t.Errorf("expected count 20, got %d", count)
	}
}

func TestSourceTypes(t *testing.T) {
	types := []SourceType{
		SourceTypeActivityLog,
		SourceTypeGmailEmail,
		SourceTypeZendeskComment,
		SourceTypeGongCall,
		SourceTypeCalendarEvent,
	}

	expectedValues := []string{
		"activity_log",
		"gmail_email",
		"zendesk_comment",
		"gong_call",
		"calendar_event",
	}

	for i, st := range types {
		if string(st) != expectedValues[i] {
			t.Errorf("SourceType %d = %q, want %q", i, st, expectedValues[i])
		}
	}
}

func TestChunkKinds(t *testing.T) {
	kinds := []ChunkKind{
		ChunkKindFull,
		ChunkKindParagraph,
		ChunkKindSpeakerTurn,
		ChunkKindWindow,
		ChunkKindSummary,
	}

	expectedValues := []string{
		"full",
		"paragraph",
		"speaker_turn",
		"window",
		"summary",
	}

	for i, ck := range kinds {
		if string(ck) != expectedValues[i] {
			t.Errorf("ChunkKind %d = %q, want %q", i, ck, expectedValues[i])
		}
	}
}

func TestProcessOptions(t *testing.T) {
	opts := ProcessOptions{
		Limit:  100,
		Offset: 0,
	}

	if opts.Limit != 100 {
		t.Errorf("Limit = %d, want 100", opts.Limit)
	}
	if opts.Offset != 0 {
		t.Errorf("Offset = %d, want 0", opts.Offset)
	}
}

func TestSourceResult(t *testing.T) {
	result := &SourceResult{
		SourceType:          SourceTypeGmailEmail,
		RecordsProcessed:    10,
		InteractionsCreated: 8,
		ChunksCreated:       15,
		JobsEnqueued:        15,
		Errors:              1,
		SkippedEmptyContent: 1,
	}

	if result.SourceType != SourceTypeGmailEmail {
		t.Errorf("SourceType = %v, want %v", result.SourceType, SourceTypeGmailEmail)
	}
	if result.RecordsProcessed != 10 {
		t.Errorf("RecordsProcessed = %d, want 10", result.RecordsProcessed)
	}
}
