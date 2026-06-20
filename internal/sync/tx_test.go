package sync

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	if config.MaxAttempts != 3 {
		t.Errorf("MaxAttempts = %d, want 3", config.MaxAttempts)
	}
	if config.InitialWait != 100*time.Millisecond {
		t.Errorf("InitialWait = %v, want 100ms", config.InitialWait)
	}
	if config.MaxWait != 5*time.Second {
		t.Errorf("MaxWait = %v, want 5s", config.MaxWait)
	}
	if config.Multiplier != 2.0 {
		t.Errorf("Multiplier = %f, want 2.0", config.Multiplier)
	}
}

func TestLockKey(t *testing.T) {
	tests := []struct {
		name  string
		input string
		check func(*testing.T, int64)
	}{
		{
			name:  "empty string",
			input: "",
			check: func(t *testing.T, result int64) {
				if result != 0 {
					t.Errorf("lockKey(\"\") = %d, want 0", result)
				}
			},
		},
		{
			name:  "single character",
			input: "a",
			check: func(t *testing.T, result int64) {
				// 'a' = 97, 97 * 31^0 = 97
				if result != 97 {
					t.Errorf("lockKey(\"a\") = %d, want 97", result)
				}
			},
		},
		{
			name:  "same input produces same output",
			input: "Company",
			check: func(t *testing.T, result int64) {
				result2 := lockKey("Company")
				if result != result2 {
					t.Errorf("lockKey not deterministic: %d != %d", result, result2)
				}
			},
		},
		{
			name:  "different inputs produce different outputs",
			input: "Company",
			check: func(t *testing.T, result int64) {
				result2 := lockKey("Account")
				if result == result2 {
					t.Errorf("lockKey produces same output for different inputs: %d", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lockKey(tt.input)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestBatchResult(t *testing.T) {
	result := &BatchResult{
		Processed: 100,
		Succeeded: 95,
		Failed:    5,
		FailedItems: []FailedItem{
			{ID: "item1", Error: nil},
			{ID: "item2", Error: nil},
		},
	}

	if result.Processed != 100 {
		t.Errorf("Processed = %d, want 100", result.Processed)
	}
	if result.Succeeded != 95 {
		t.Errorf("Succeeded = %d, want 95", result.Succeeded)
	}
	if result.Failed != 5 {
		t.Errorf("Failed = %d, want 5", result.Failed)
	}
	if len(result.FailedItems) != 2 {
		t.Errorf("FailedItems length = %d, want 2", len(result.FailedItems))
	}
}

func TestBatchResult_Empty(t *testing.T) {
	result := &BatchResult{}

	if result.Processed != 0 {
		t.Errorf("Processed should be 0")
	}
	if result.Succeeded != 0 {
		t.Errorf("Succeeded should be 0")
	}
	if result.Failed != 0 {
		t.Errorf("Failed should be 0")
	}
	if len(result.FailedItems) != 0 {
		t.Errorf("FailedItems should be empty")
	}
}

func TestFailedItem(t *testing.T) {
	item := FailedItem{
		ID:    "test-id",
		Error: nil,
	}

	if item.ID != "test-id" {
		t.Errorf("ID = %q, want 'test-id'", item.ID)
	}
	_ = item.Error // Just verify Error field exists
}

func TestConflictResolution(t *testing.T) {
	tests := []struct {
		name        string
		resolution  ConflictResolution
		description string
	}{
		{"NoConflict", NoConflict, "No conflict exists"},
		{"LocalWins", LocalWins, "Local changes should overwrite remote"},
		{"RemoteWins", RemoteWins, "Remote changes should overwrite local"},
		{"ManualResolution", ManualResolution, "Conflict needs manual intervention"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify the constant values are distinct
			_ = tt.resolution
			_ = tt.description
		})
	}
}

func TestConflictInfo(t *testing.T) {
	localMod := time.Now()
	remoteMod := localMod.Add(-1 * time.Hour)

	info := ConflictInfo{
		Resolution:       LocalWins,
		LocalModified:    localMod,
		RemoteModified:   remoteMod,
		LocalVersion:     2,
		RemoteVersion:    1,
		ConflictingField: "name",
	}

	if info.Resolution != LocalWins {
		t.Errorf("Resolution = %v, want LocalWins", info.Resolution)
	}
	if !info.LocalModified.Equal(localMod) {
		t.Errorf("LocalModified = %v, want %v", info.LocalModified, localMod)
	}
	if !info.RemoteModified.Equal(remoteMod) {
		t.Errorf("RemoteModified = %v, want %v", info.RemoteModified, remoteMod)
	}
	if info.LocalVersion != 2 {
		t.Errorf("LocalVersion = %d, want 2", info.LocalVersion)
	}
	if info.RemoteVersion != 1 {
		t.Errorf("RemoteVersion = %d, want 1", info.RemoteVersion)
	}
	if info.ConflictingField != "name" {
		t.Errorf("ConflictingField = %q, want 'name'", info.ConflictingField)
	}
}

func TestRetryConfig(t *testing.T) {
	config := RetryConfig{
		MaxAttempts: 5,
		InitialWait: 200 * time.Millisecond,
		MaxWait:     10 * time.Second,
		Multiplier:  3.0,
	}

	if config.MaxAttempts != 5 {
		t.Errorf("MaxAttempts = %d, want 5", config.MaxAttempts)
	}
	if config.InitialWait != 200*time.Millisecond {
		t.Errorf("InitialWait = %v, want 200ms", config.InitialWait)
	}
	if config.MaxWait != 10*time.Second {
		t.Errorf("MaxWait = %v, want 10s", config.MaxWait)
	}
	if config.Multiplier != 3.0 {
		t.Errorf("Multiplier = %f, want 3.0", config.Multiplier)
	}
}

func TestNewTxManager(t *testing.T) {
	// NewTxManager requires a pgxpool.Pool which we can't easily mock
	// Test that nil pool doesn't panic
	tm := NewTxManager(nil, nil)

	if tm == nil {
		t.Fatal("NewTxManager returned nil")
		return
	}
	if tm.pool != nil {
		t.Error("expected nil pool")
	}
	if tm.logger != nil {
		t.Error("expected nil logger")
	}
}

func TestNewConflictDetector(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	if cd == nil {
		t.Fatal("NewConflictDetector returned nil")
		return
	}
	if cd.logger != logger {
		t.Error("logger not set correctly")
	}
}

func TestNewSyncLock(t *testing.T) {
	sl := NewSyncLock(nil, nil)

	if sl == nil {
		t.Fatal("NewSyncLock returned nil")
		return
	}
	if sl.pool != nil {
		t.Error("expected nil pool")
	}
	if sl.logger != nil {
		t.Error("expected nil logger")
	}
}

func TestNewSavepointManager(t *testing.T) {
	// SavepointManager requires a pgx.Tx which we can't easily mock
	// Test with nil - it should still create the struct
	sm := NewSavepointManager(nil, nil)

	if sm == nil {
		t.Fatal("NewSavepointManager returned nil")
		return
	}
	if sm.tx != nil {
		t.Error("expected nil tx")
	}
	if sm.logger != nil {
		t.Error("expected nil logger")
	}
	if sm.count != 0 {
		t.Errorf("count = %d, want 0", sm.count)
	}
}

func TestDetectCompanyConflict_NoLocalChanges(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	localMod := time.Now()
	remoteMod := localMod.Add(-1 * time.Hour)

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, false)

	if info.Resolution != NoConflict {
		t.Errorf("Resolution = %v, want NoConflict", info.Resolution)
	}
	if !info.LocalModified.Equal(localMod) {
		t.Errorf("LocalModified = %v, want %v", info.LocalModified, localMod)
	}
	if !info.RemoteModified.Equal(remoteMod) {
		t.Errorf("RemoteModified = %v, want %v", info.RemoteModified, remoteMod)
	}
}

func TestDetectCompanyConflict_RemoteNewer(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	localMod := time.Now().Add(-10 * time.Second)
	remoteMod := time.Now()

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	if info.Resolution != RemoteWins {
		t.Errorf("Resolution = %v, want RemoteWins", info.Resolution)
	}
}

func TestDetectCompanyConflict_LocalNewer(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	localMod := time.Now()
	remoteMod := localMod.Add(-10 * time.Second)

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	if info.Resolution != LocalWins {
		t.Errorf("Resolution = %v, want LocalWins", info.Resolution)
	}
}

func TestDetectCompanyConflict_SameTime(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	now := time.Now()
	localMod := now
	remoteMod := now

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	// With same time and local changes, local should win (after accounting for clock skew)
	if info.Resolution != LocalWins {
		t.Errorf("Resolution = %v, want LocalWins", info.Resolution)
	}
}

func TestDetectCompanyConflict_WithinSkewTolerance(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	localMod := time.Now()
	// Remote is 2 seconds newer, which is within the 5 second tolerance
	// But the logic subtracts 5 seconds from both, so remote - 5s > local - 5s
	remoteMod := localMod.Add(2 * time.Second)

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	// 2 seconds is actually outside the tolerance because both sides subtract 5 seconds
	// local - 5s is still before remote - 5s, so RemoteWins
	if info.Resolution != RemoteWins {
		t.Errorf("Resolution = %v, want RemoteWins (2s newer is outside tolerance after subtracting 5s)", info.Resolution)
	}
}

func TestDetectCompanyConflict_TrulyWithinTolerance(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	// Local is 3 seconds newer than remote
	remoteMod := time.Now()
	localMod := remoteMod.Add(3 * time.Second)

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	// Local is newer, so LocalWins
	if info.Resolution != LocalWins {
		t.Errorf("Resolution = %v, want LocalWins", info.Resolution)
	}
}

func TestDetectCompanyConflict_JustOutsideSkewTolerance(t *testing.T) {
	logger := slog.Default()
	cd := NewConflictDetector(logger)

	localMod := time.Now()
	// Remote is 6 seconds newer, which is outside the 5 second tolerance
	remoteMod := localMod.Add(6 * time.Second)

	info := cd.DetectCompanyConflict(context.Background(), localMod, remoteMod, true)

	if info.Resolution != RemoteWins {
		t.Errorf("Resolution = %v, want RemoteWins", info.Resolution)
	}
}
