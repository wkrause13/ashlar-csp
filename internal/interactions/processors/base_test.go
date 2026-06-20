package processors

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/interactions"
)

func TestConvertProcessOptions(t *testing.T) {
	companyIDBytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	var companyID pgtype.UUID
	companyID.Bytes = companyIDBytes
	companyID.Valid = true

	sinceTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		opts  interactions.ProcessOptions
		check func(*testing.T, BackfillParams)
	}{
		{
			name: "all fields set",
			opts: interactions.ProcessOptions{
				CompanyID: &companyID,
				Since:     &sinceTime,
			},
			check: func(t *testing.T, p BackfillParams) {
				if !p.CompanyID.Valid {
					t.Error("CompanyID should be valid")
				}
				if p.CompanyID.Bytes != companyIDBytes {
					t.Error("CompanyID bytes not set correctly")
				}
				if !p.Since.Valid {
					t.Error("Since should be valid")
				}
				if !p.Since.Time.Equal(sinceTime) {
					t.Errorf("Since = %v, want %v", p.Since.Time, sinceTime)
				}
			},
		},
		{
			name: "only company ID set",
			opts: interactions.ProcessOptions{
				CompanyID: &companyID,
			},
			check: func(t *testing.T, p BackfillParams) {
				if !p.CompanyID.Valid {
					t.Error("CompanyID should be valid")
				}
				if p.Since.Valid {
					t.Error("Since should not be valid")
				}
			},
		},
		{
			name: "only since set",
			opts: interactions.ProcessOptions{
				Since: &sinceTime,
			},
			check: func(t *testing.T, p BackfillParams) {
				if p.CompanyID.Valid {
					t.Error("CompanyID should not be valid")
				}
				if !p.Since.Valid {
					t.Error("Since should be valid")
				}
			},
		},
		{
			name: "no fields set",
			opts: interactions.ProcessOptions{
				CompanyID: nil,
				Since:     nil,
			},
			check: func(t *testing.T, p BackfillParams) {
				if p.CompanyID.Valid {
					t.Error("CompanyID should not be valid")
				}
				if p.Since.Valid {
					t.Error("Since should not be valid")
				}
			},
		},
		{
			name: "empty company ID",
			opts: interactions.ProcessOptions{
				CompanyID: &pgtype.UUID{},
				Since:     nil,
			},
			check: func(t *testing.T, p BackfillParams) {
				// Even if companyID is passed but empty/invalid, it gets copied
				if p.CompanyID.Valid {
					t.Error("CompanyID should not be valid when source is invalid")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertProcessOptions(tt.opts)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestBackfillParams(t *testing.T) {
	// Test that BackfillParams can be created and used
	companyIDBytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	params := BackfillParams{
		CompanyID: pgtype.UUID{
			Bytes: companyIDBytes,
			Valid: true,
		},
		Since: pgtype.Timestamptz{
			Time:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			Valid: true,
		},
	}

	if !params.CompanyID.Valid {
		t.Error("CompanyID should be valid")
	}
	if !params.Since.Valid {
		t.Error("Since should be valid")
	}
}

func TestNewBaseProcessor(t *testing.T) {
	// Store can be nil; tests can inject fakes where needed.
	processor := NewBaseProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewBaseProcessor returned nil")
		return
	}
	if processor.store != nil {
		t.Error("expected nil store")
	}
	if processor.logger != nil {
		t.Error("expected nil logger")
	}
	if processor.textChunker == nil {
		t.Error("textChunker should be initialized")
	}
}

func TestBaseProcessor_Getters(t *testing.T) {
	processor := NewBaseProcessor(nil, nil)

	// Test getters don't panic with nil values
	if store := processor.GetStore(); store != nil {
		t.Error("GetStore() should return nil")
	}
	if logger := processor.GetLogger(); logger != nil {
		t.Error("GetLogger() should return nil")
	}
	if chunker := processor.GetTextChunker(); chunker == nil {
		t.Error("GetTextChunker() should return non-nil")
	}
}

func TestBaseProcessor_SaveInteractionWithChunks(t *testing.T) {
	companyIDBytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	var companyID pgtype.UUID
	companyID.Bytes = companyIDBytes
	companyID.Valid = true

	sourceIDBytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	var sourceID pgtype.UUID
	sourceID.Bytes = sourceIDBytes
	sourceID.Valid = true

	startMs := 0
	endMs := 5000

	tests := []struct {
		name        string
		interaction *interactions.Interaction
		chunks      []interactions.ChunkData
		wantError   bool
		errorCheck  func(*testing.T, interactions.SourceResult, error)
	}{
		{
			name: "single interaction with single chunk",
			interaction: &interactions.Interaction{
				CompanyID:       companyID,
				SourceType:      interactions.SourceTypeActivityLog,
				SourceRecordID:  sourceID,
				OccurredAt:      time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC),
				Title:           "Test Interaction",
				Preview:         "Test preview",
				ConversationKey: "test-key",
				Metadata:        map[string]interface{}{"key": "value"},
			},
			chunks: []interactions.ChunkData{
				{
					ChunkIndex:  0,
					ChunkKind:   interactions.ChunkKindFull,
					Content:     "Test content",
					ContentHash: []byte{1, 2, 3},
					StartMs:     &startMs,
					EndMs:       &endMs,
					Speaker:     "John Doe",
				},
			},
			wantError: false,
			errorCheck: func(t *testing.T, result interactions.SourceResult, err error) {
				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
				if result.InteractionsCreated != 1 {
					t.Errorf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
				}
				if result.ChunksCreated != 1 {
					t.Errorf("ChunksCreated = %d, want 1", result.ChunksCreated)
				}
				if result.JobsEnqueued != 1 {
					t.Errorf("JobsEnqueued = %d, want 1", result.JobsEnqueued)
				}
			},
		},
		{
			name: "single interaction with multiple chunks",
			interaction: &interactions.Interaction{
				CompanyID:       companyID,
				SourceType:      interactions.SourceTypeGongCall,
				SourceRecordID:  sourceID,
				OccurredAt:      time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC),
				Title:           "Test Call",
				Preview:         "Call preview",
				ConversationKey: "call-123",
				Metadata:        map[string]interface{}{"duration": 300},
			},
			chunks: []interactions.ChunkData{
				{
					ChunkIndex:  0,
					ChunkKind:   interactions.ChunkKindSpeakerTurn,
					Content:     "Hello world",
					ContentHash: []byte{1, 2, 3},
				},
				{
					ChunkIndex:  1,
					ChunkKind:   interactions.ChunkKindSpeakerTurn,
					Content:     "Goodbye world",
					ContentHash: []byte{4, 5, 6},
				},
				{
					ChunkIndex:  2,
					ChunkKind:   interactions.ChunkKindSummary,
					Content:     "Summary of call",
					ContentHash: []byte{7, 8, 9},
				},
			},
			wantError: false,
			errorCheck: func(t *testing.T, result interactions.SourceResult, err error) {
				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
				if result.InteractionsCreated != 1 {
					t.Errorf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
				}
				if result.ChunksCreated != 3 {
					t.Errorf("ChunksCreated = %d, want 3", result.ChunksCreated)
				}
				if result.JobsEnqueued != 3 {
					t.Errorf("JobsEnqueued = %d, want 3", result.JobsEnqueued)
				}
			},
		},
		{
			name: "interaction with no chunks",
			interaction: &interactions.Interaction{
				CompanyID:       companyID,
				SourceType:      interactions.SourceTypeGmailEmail,
				SourceRecordID:  sourceID,
				OccurredAt:      time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC),
				Title:           "Test Email",
				Preview:         "Email preview",
				ConversationKey: "email-thread-123",
				Metadata:        map[string]interface{}{"subject": "Test"},
			},
			chunks:    []interactions.ChunkData{},
			wantError: false,
			errorCheck: func(t *testing.T, result interactions.SourceResult, err error) {
				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
				if result.InteractionsCreated != 1 {
					t.Errorf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
				}
				if result.ChunksCreated != 0 {
					t.Errorf("ChunksCreated = %d, want 0", result.ChunksCreated)
				}
				if result.JobsEnqueued != 0 {
					t.Errorf("JobsEnqueued = %d, want 0", result.JobsEnqueued)
				}
			},
		},
		{
			name: "interaction with empty title - sanitization",
			interaction: &interactions.Interaction{
				CompanyID:       companyID,
				SourceType:      interactions.SourceTypeCalendarEvent,
				SourceRecordID:  sourceID,
				OccurredAt:      time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC),
				Title:           "\xff\xfe Invalid UTF-8 \xc0\x80",
				Preview:         "Valid preview",
				ConversationKey: "valid-key",
				Metadata:        nil,
			},
			chunks: []interactions.ChunkData{
				{
					ChunkIndex:  0,
					ChunkKind:   interactions.ChunkKindFull,
					Content:     "Valid content",
					ContentHash: []byte{1, 2, 3},
				},
			},
			wantError: false,
			errorCheck: func(t *testing.T, result interactions.SourceResult, err error) {
				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
				if result.InteractionsCreated != 1 {
					t.Errorf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			w := newFakeWriter()
			processor := NewBaseProcessor(nil, nil)
			result := &interactions.SourceResult{
				SourceType: tt.interaction.SourceType,
			}

			// Run the method being tested
			err := processor.SaveInteractionWithChunks(ctx, w, tt.interaction, tt.chunks, result)

			// Check results using the provided check function
			if tt.errorCheck != nil {
				tt.errorCheck(t, *result, err)
			}
		})
	}
}

func TestBaseProcessor_SaveInteractionWithChunks_NilValues(t *testing.T) {
	ctx := context.Background()

	w := newFakeWriter()
	processor := NewBaseProcessor(nil, nil)

	// Create test data
	companyIDBytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	var companyID pgtype.UUID
	companyID.Bytes = companyIDBytes
	companyID.Valid = true

	sourceIDBytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	var sourceID pgtype.UUID
	sourceID.Bytes = sourceIDBytes
	sourceID.Valid = true

	inter := &interactions.Interaction{
		CompanyID:       companyID,
		SourceType:      interactions.SourceTypeActivityLog,
		SourceRecordID:  sourceID,
		OccurredAt:      time.Now(),
		Title:           "Test Interaction",
		Preview:         "Test preview",
		ConversationKey: "test-key",
		Metadata:        map[string]interface{}{"key": "value"},
	}

	chunks := []interactions.ChunkData{
		{
			ChunkIndex:  0,
			ChunkKind:   interactions.ChunkKindFull,
			Content:     "Test content",
			ContentHash: []byte{1, 2, 3},
		},
	}

	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeActivityLog,
	}

	// Run the method - should succeed with mock
	err := processor.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
	if err != nil {
		t.Errorf("SaveInteractionWithChunks failed: %v", err)
	}

	// Verify counters were incremented
	if result.InteractionsCreated != 1 {
		t.Errorf("InteractionsCreated = %d, want 1", result.InteractionsCreated)
	}
	if result.ChunksCreated != 1 {
		t.Errorf("ChunksCreated = %d, want 1", result.ChunksCreated)
	}
	if result.JobsEnqueued != 1 {
		t.Errorf("JobsEnqueued = %d, want 1", result.JobsEnqueued)
	}
}
